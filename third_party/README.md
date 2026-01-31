# third_party

本目录存放第三方 proto 定义，仅作为 `protoc` 的 import path 使用。

## 内容

| 路径 | 来源 | 许可 |
| --- | --- | --- |
| `google/rpc/code.proto` | [googleapis/googleapis](https://github.com/googleapis/googleapis/tree/master/google/rpc) `google/rpc` | Apache-2.0 |
| `google/rpc/error_details.proto` | 同上 | Apache-2.0 |
| `google/rpc/http.proto` | 同上 | Apache-2.0 |
| `google/rpc/status.proto` | 同上 | Apache-2.0 |
| `google/rpc/README.md` | 同上 | Apache-2.0 |

## 用途

仓库自身的 proto（`proto/protox/status/*.proto` 以及各业务 proto）会 import `google/rpc/code.proto`、
`google/rpc/error_details.proto`、`google/rpc/http.proto`、`google/rpc/status.proto`，
编译时通过 `-I third_party` 解析这些 import。

这些文件**不会**被编译进本模块：它们声明的 `go_package` 指向 `google.golang.org/genproto/googleapis/rpc/...`，
Go 代码使用的是该模块提供的类型（见 `go.mod` 中的 `google.golang.org/genproto/googleapis/rpc`），
而不是本目录下的文件。

## 许可

本目录下的文件保留上游 Apache-2.0 许可头；仓库根目录的 [LICENSE](../LICENSE) 是本项目自身代码的 MIT 许可。
两者并存不冲突——第三方文件按其各自许可条款使用。

## 更新方式

从上游同步时保留原有的文件头与许可声明，不要改写其中的版权信息。
