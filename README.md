# grpc-go-adapter

本仓库提供两个 protoc 插件：

- `protoc-gen-go-grpc-adapter`：为每个 service 生成进程内/远程可路由的客户端适配器（详见下文）。
- `protoc-gen-gopool`：为每个 protobuf message 生成 `sync.Pool` 对象池代码（见 [protoc-gen-gopool](#protoc-gen-gopool)）。

## protoc-gen-go-grpc-adapter

`protoc-gen-go-grpc-adapter` 是一个 protoc 插件：读取 .proto，为每个 service 生成一个客户端适配器 `XxxClientAdapter`。适配器实现 `protoc-gen-go-grpc` 生成的 `XxxClient` 接口，同时持有本地 `XxxServer`（进程内直调，**完全不经过 gRPC**）与真实的 `XxxClient`（走 gRPC 网络），由构造参数和可选的路由函数决定每个 RPC 走哪边。

```go
// 生成代码的用法
client := orderpb.NewOrderServiceClientAdapter(orderpb.OrderServiceClientAdapterOptions{
    Server:    localServer,  // 进程内实现
    Client:    remoteClient, // 真实 gRPC 客户端，可为 nil
    UseServer: true,         // 默认走本地
    Route: func(ctx context.Context, fullMethod string) (bool, bool) {
        // 例外：WatchOrders 固定走远端
        if fullMethod == orderpb.OrderService_WatchOrders_FullMethodName {
            return false, true
        }
        return false, false
    },
})

resp, err := client.CreateOrder(ctx, req) // 直接调 localServer.CreateOrder，不经过 gRPC
```

适用场景：

- 同一份实现既要通过 gRPC 暴露给外部，又要在进程内被其它模块直接调用（省掉序列化与网络开销）；
- 区分部署形态：测试/生产环境里微服务各自独立部署，服务之间通过网络调用；本地开发调试时把依赖服务以进程内实现注入，直接走方法调用，不必拉起一串依赖服务；
- 迁移/灰度期：部分方法走本地实现，部分走远端；
- 测试：用真实的 server 实现替换掉网络链路。

### 支持的 RPC 类型

| RPC 类型 | 生成结果 |
| --- | --- |
| unary | 本地路径直接调用 `Server.Method(ctx, req)`；远端路径调用 `Client.Method(ctx, req, opts...)` |
| server-streaming | 生成 `Recv` 包装类型，桥接到 `Server.Method(req, stream)` |
| client-streaming | 生成 `Send`/`CloseAndRecv`（客户端侧）与 `Recv`/`SendAndClose`（服务端侧）包装类型 |
| bidirectional | 双向 channel 桥接，收发可并发 |

流式通过内存 channel 桥接，ctx 取消、`io.EOF`、status 错误、header/trailer 都按 gRPC 语义对齐。

### 安装

```bash
go install github.com/soyacen/grpc-go-adapter/cmd/protoc-gen-go-grpc-adapter@latest
```

环境要求：Go 1.25+，以及 `protoc`、`protoc-gen-go`、`protoc-gen-go-grpc`。

### 使用

```bash
protoc -I . \
  --go_out=.              --go_opt=module=example.com/project \
  --go-grpc_out=.         --go-grpc_opt=module=example.com/project \
  --go-grpc-adapter_out=. --go-grpc-adapter_opt=module=example.com/project \
  api/order.proto
```

输出 `api/order_grpc_adapter.pb.go`，与 `order_grpc.pb.go` 同目录、同 package，因此不需要额外的 import。

插件参数：

| 参数 | 说明 |
| --- | --- |
| `adapter_package=<import path>` | 生成代码 import 的运行时包，默认 `github.com/soyacen/grpc-go-adapter/adapter`；fork 本仓库后可用它替换 |
| `paths=source_relative`、`module=` | 与 `protoc-gen-go` 完全一致（由 protogen 提供） |
| `--version` | 打印插件版本 |

生成规则与 `protoc-gen-go-grpc` 保持一致：文件头 + versions 块、`source:` 行、只处理含 service 的 proto、设置 `SupportedFeatures` 与 Editions 上下限。

### 生成的 API

以 `service OrderService` 为例：

```go
type OrderServiceClientAdapterOptions struct {
    Server            OrderServiceServer
    Client            OrderServiceClient
    UseServer         bool
    Route             func(ctx context.Context, fullMethod string) (useServer bool, ok bool)
    UnaryInterceptor  grpc.UnaryClientInterceptor
    StreamInterceptor grpc.StreamClientInterceptor
}

func NewOrderServiceClientAdapter(opts OrderServiceClientAdapterOptions) OrderServiceClient
```

适配器方法的签名与 `OrderServiceClient` 完全一致，可以直接放进任何期望 `OrderServiceClient` 的代码里。类型引用使用 pb 包里的兼容别名（如 `OrderService_WatchOrdersClient`、`OrderService_WatchOrdersServer`），因此同时兼容新版 generic 流式接口与旧版非 generic 的 `protoc-gen-go-grpc` 产物。

### 路由规则

每次调用按以下顺序决定目标，完整方法名形如 `/order.v1.OrderService/CreateOrder`：

1. `Route(ctx, fullMethod)` 返回 `ok == true` 时，采用它给出的结果；
2. 否则用服务级默认值 `UseServer`；
3. 若选中的一侧为 `nil`，自动回退到另一侧；
4. 两侧都是 `nil` 时返回 `codes.Unavailable`（`adapter.ErrNoTarget`）。

### 本地路径的语义与限制

- **不经过 gRPC 传输层**：本地调用不会产生 peer/stats/tracing/压缩等传输层数据。
- **CallOption 被忽略**：本地路径直接调方法，`opts ...grpc.CallOption` 只透传给远端路径。
- **流式缓冲**：每个方向各缓冲 64 条消息，缓冲满则发送方阻塞（等价于 gRPC 流控窗口耗尽）；因此「先发完所有请求再读响应」这类写法在本地路径同样成立。
- **消息复制**：本地路径会把消息复制进调用方提供的对象（对齐 gRPC 的编解码语义），所以调用方可以复用请求对象。
- **取消**：取消 ctx 会让阻塞中的收发立即返回 `Canceled`/`DeadlineExceeded`；如果服务端方法还没返回，它的 ctx 也会被取消。
- **header/trailer**：`SetHeader`/`SendHeader`/`SetTrailer` 会被记录并以 best-effort 暴露，`Header()` 不会阻塞等待（与真实 gRPC 不同）。
- **拦截器**：`UnaryInterceptor`/`StreamInterceptor` 只作用于本地路径；因为本地路径没有 `grpc.ClientConn`，拦截器收到的 `cc` 为 `nil`。走远端时由真实 `ClientConn` 上的拦截器生效。

### 示例

`examples/order` 既是可运行 demo，也是端到端测试的载体：

```bash
make example   # 等价于 go run ./examples/order
```

它用两个名字不同的内存实现（`local`、`remote`）演示四种 RPC 与四种路由形态，order id 的前缀说明到底是谁处理了请求：

```
1. local only: Server is set, Client is nil, UseServer is true
   CreateOrder        -> local-1
   WatchOrders        -> [local-2/event-0 local-3/event-1 local-4/event-2]
   BulkCreate         -> [local-5 local-6 local-7]
   Sync               -> local:created
2. remote only: Client is set, Server is nil, UseServer is true
   CreateOrder        -> remote-1
3. mixed: UseServer is true, but Route sends WatchOrders over the network
   CreateOrder        -> local-8
   WatchOrders        -> [remote-8/event-0 remote-9/event-1 remote-10/event-2]
4. neither side is configured
   CreateOrder        -> error: rpc error: code = Unavailable desc = grpc-go-adapter: neither server nor client is configured
```

示例里的「远端」是真实 gRPC server/client，通过 `grpc/test/bufconn` 在内存里连接，因此不需要网络，也不占用端口。

### 开发

```bash
make build             # go build ./...
make test              # go test ./...
make vet               # go vet ./...
make example           # 运行示例
make generate          # 用 protoc 重新生成 examples/order/orderpb
make check-generated   # 生成到临时目录后与仓库内文件 diff（CI 用）
```

从源码单独构建 gopool 插件：

```bash
go build -o protoc-gen-gopool ./cmd/protoc-gen-gopool
```

目录结构：

```
├── adapter/                        # 生成代码依赖的运行时（路由、流式桥接、拦截器）
├── cmd/protoc-gen-go-grpc-adapter/ # grpc-adapter 插件入口
├── cmd/protoc-gen-gopool/          # gopool 插件入口（对象池代码生成）
├── internal/gengrpcadapter/        # grpc-adapter 代码生成逻辑
└── examples/order/                 # 示例 proto + 生成代码 + demo + 端到端测试
```

## protoc-gen-gopool

`protoc-gen-gopool` 是一个 protoc 插件：读取 .proto，为其中定义的每个**顶层 message** 生成一套基于 `sync.Pool` 的对象池代码（池变量 + `GetXxx` / `PutXxx` 方法），输出到与 `.pb.go` 同目录、同 package 的 `<file>.pb.pool.go`。适用于高频创建/销毁 protobuf 消息的场景，通过复用对象减少内存分配与 GC 压力。生成的代码与消息处于同一个包，因此类型引用无需包限定，调用方也无需额外 import。

### 安装

```bash
go install github.com/soyacen/grpc-go-adapter/cmd/protoc-gen-gopool@latest
```

环境要求：Go 1.25+，以及 `protoc`、`protoc-gen-go`。

### 使用

```bash
protoc -I . \
  --go_out=.    --go_opt=paths=source_relative \
  --gopool_out=. --gopool_opt=paths=source_relative \
  example/person.proto
```

`--gopool_out` 会为 `person.proto` 中定义的每个顶层 message 生成 `person.pb.pool.go`。`paths=source_relative`、`module=` 与 `protoc-gen-go` 完全一致（由 protogen 提供）；`experimental_strip_nonfunctional_codegen` 用于 Editions 差异比较；`--version` 打印插件版本（当前 `v0.0.1`）。

### 生成的代码

给定 `example/person.proto`：

```protobuf
syntax = "proto3";

package example;

option go_package = "./example";

message Person {
  string name = 1;
  int32 age = 2;
}
```

插件生成 `person.pb.pool.go`（与 `Person` 同 package）：

```go
// PersonPool is a sync.Pool for Person
var PersonPool = &sync.Pool{
    New: func() interface{} {
        return &Person{}
    },
}

// GetPerson gets a Person from the pool
func GetPerson() *Person {
    return PersonPool.Get().(*Person)
}

// PutPerson puts a Person back to the pool
func PutPerson(m *Person) {
    // Reset the message before putting it back to the pool
    m.Reset()
    PersonPool.Put(m)
}
```

### 在你的代码中使用

```go
package main

import "your-project/example"

func main() {
    person := example.GetPerson() // 从池中获取
    person.Name = "John Doe"
    person.Age = 30
    // ... 使用对象 ...
    example.PutPerson(person) // 归还（内部已 Reset）
}
```

### 优势

- **减少分配**：复用消息对象，降低内存分配与 GC 压力。
- **零侵入**：不改动原始 protobuf 消息结构，仅追加同包代码。
- **线程安全**：基于 `sync.Pool` 实现，可跨 goroutine 使用。
- **自动清理**：`PutXxx` 在入池前调用 `Reset()`，避免脏字段被复用。

### 注意事项

- 只为 `.proto` 中的**顶层 message** 生成对象池，嵌套 message 不会单独生成。
- `Put` 会调用 `Reset()` 清空状态；对象归还后**不得**再持有或使用原引用，否则会与池中复用产生数据竞争。
- 从 `Get` 取出的对象可能是被复用过的，`Reset` 只保证字段回到默认值——使用前需自行赋满所有要用到的字段。
- 对包含不可安全重置/复用资源的消息，或生命周期不明确的消息，应谨慎入池。
- `sync.Pool` 中的对象可能在任意 GC 周期被丢弃，不能把它当作对象缓存或计数手段。

## License

MIT
