# CAS - Central Authentication Server

CAS Protocol 3.0 单点登录系统实现，使用 Go + SQLite 构建。

## 架构

三个服务协同工作：

| 服务 | 域名 | 端口 | 角色 |
|------|------|------|------|
| CAS Server | cas.qiandu.com | 8443 | 认证服务器 |
| WWW App | www.qiandu.com | 8081 | CAS 客户端 |
| Mail App | mail.qiandu.com | 8082 | CAS 客户端 |

## 快速开始

```bash
# 1. 配置 /etc/hosts
sudo sh -c 'echo "127.0.0.1 cas.qiandu.com www.qiandu.com mail.qiandu.com" >> /etc/hosts'

# 2. 构建并启动
./scripts/setup.sh

# 3. 在三个终端分别运行
go run ./cmd/casserver
go run ./cmd/webapp
go run ./cmd/mailapp
```

## SSO 测试流程

1. 浏览器访问 http://www.qiandu.com:8081/private → 被重定向到 CAS 登录
2. 输入账号密码（admin/admin123 或 zhangsan/123456）→ 登录成功回到 www
3. 访问 http://mail.qiandu.com:8082/private → 无感登录（TGC 有效，无需再次输入密码）
4. 访问 http://cas.qiandu.com:8443/logout → 单点登出，所有应用退出登录

## 核心流程

### SSO 首次登录
```
Browser → www.qiandu.com/private (无session)
        → cas.qiandu.com/login?service=... (无TGC，显示登录表单)
        → POST /login (验证凭据，创建TGT+TGC+ST)
        → www.qiandu.com/cas/callback?ticket=ST-xxx
        → 后端向 cas.qiandu.com/serviceValidate 验证ST
        → 创建本地session → 显示受保护页面
```

### SSO 二次登录（已有TGC）
```
Browser → mail.qiandu.com/private (无session)
        → cas.qiandu.com/login?service=... (TGC有效，跳过登录)
        → mail.qiandu.com/cas/callback?ticket=ST-yyy
        → 验证ST → 创建本地session → 无感登录
```

### 单点登出（SLO）
```
Browser → cas.qiandu.com/logout
        → CAS查找TGT下所有ST → 对每个服务发送SAML LogoutRequest
        → 各服务销毁本地session
        → 清除TGC Cookie
```

## 项目结构

```
├── cmd/
│   ├── casserver/     # CAS 认证服务器入口
│   ├── webapp/        # www.qiandu.com 入口
│   └── mailapp/       # mail.qiandu.com 入口
├── internal/
│   ├── server/        # CAS 服务器核心 (login, logout, validate, slo)
│   ├── client/        # CAS 客户端中间件 (auth, callback, slo)
│   ├── store/         # SQLite 持久层 (users, tickets, services)
│   ├── ticket/        # 票据ID生成 (TGT, ST, PGT, PT)
│   ├── session/       # 客户端内存session存储
│   └── xmlutil/       # CAS 协议 XML 响应
├── templates/         # HTML 页面模板
└── scripts/           # 环境配置脚本
```

## CAS 协议票据

| 票据 | 格式 | 有效期 | 用途 |
|------|------|--------|------|
| TGT | TGT-{32char} | 2小时 | 服务器端会话，存在 DB |
| TGC | Cookie: TGT ID | 2小时 | 浏览器持有，仅发往 cas.qiandu.com |
| ST | ST-{32char} | 10秒 | 一次性使用，绑定 service_url |
