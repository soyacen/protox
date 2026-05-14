# CAS 3.0 单点登录系统 — 技术文档

> 版本：1.0 | 模块：github.com/soyacen/cas | Go 1.25.9 | SQLite 3

---

## 目录

1. [概述](#1-概述)
2. [系统架构](#2-系统架构)
3. [CAS 协议详解](#3-cas-协议详解)
4. [SSO 首次登录流程](#4-sso-首次登录流程)
5. [SSO 二次登录流程](#5-sso-二次登录流程已有tgc)
6. [单点登出（SLO）流程](#6-单点登出slo流程)
7. [CAS 服务器实现](#7-cas-服务器实现)
8. [CAS 客户端实现](#8-cas-客户端实现)
9. [数据存储层](#9-数据存储层)
10. [票据系统](#10-票据系统)
11. [Session 管理](#11-session-管理)
12. [XML 协议层](#12-xml-协议层)
13. [安全机制](#13-安全机制)
14. [部署指南](#14-部署指南)
15. [API 参考](#15-api-参考)
16. [配置参数](#16-配置参数)

---

## 1. 概述

### 1.1 项目背景

CAS（Central Authentication Service）是 Yale 大学发起的企业级单点登录（SSO）协议，旨在解决多应用系统间的一次登录、全系统通行问题。本项目实现了 CAS Protocol 3.0 的核心功能，包含一个认证服务器和两个客户端应用，完整演示 SSO + SLO 全流程。

### 1.2 CAS 协议简介

CAS 协议的核心思想是**票据（Ticket）机制**：用户在 CAS 服务器完成身份认证后，获得一个全局会话凭证（TGT），此后访问任何已注册的 CAS 客户端应用时，CAS 服务器通过 TGT 自动签发一次性服务票据（ST），客户端应用通过后端通道向 CAS 服务器验证 ST 的有效性，从而完成身份确认——用户无需再次输入密码。

CAS 协议版本演进：

| 版本 | 特性 |
|------|------|
| CAS 1.0 | 基础 SSO，`/validate` 返回纯文本 |
| CAS 2.0 | XML 响应，`/serviceValidate`，代理票据 |
| CAS 3.0 | SAML SLO，`/proxyValidate`，属性释放 |

### 1.3 技术栈选型

| 组件 | 选型 | 理由 |
|------|------|------|
| 语言 | Go 1.25.9 | 编译型、高并发、标准库强大 |
| Web 框架 | net/http | 零依赖，路由清晰，满足需求 |
| 模板引擎 | html/template | Go 标准库，自动转义防 XSS |
| 数据库 | SQLite 3 | 零配置嵌入式，单文件部署，适合 SSO 票据存储 |
| 密码哈希 | bcrypt | 自适应成本因子，抗暴力破解 |
| 驱动 | github.com/mattn/go-sqlite3 | CGO，最成熟的 Go SQLite 驱动 |
| 加密 | crypto/rand + encoding/base64 | 票据 ID 生成，密码学安全随机数 |

---

## 2. 系统架构

### 2.1 三服务拓扑

```
                    ┌─────────────────────┐
                    │   cas.qiandu.com    │
                    │   CAS Server :8443  │
                    │                     │
                    │  /login             │
                    │  /logout            │
                    │  /validate          │
                    │  /serviceValidate   │
                    │  /proxy             │
                    │  /proxyValidate     │
                    └──────┬──────┬───────┘
                           │      │
            ST 签发/验证    │      │     ST 签发/验证
          (HTTP 302 + XML) │      │   (HTTP 302 + XML)
                           │      │
              ┌────────────┘      └────────────┐
              │                                  │
    ┌─────────▼─────────┐            ┌──────────▼────────┐
    │ www.qiandu.com    │            │ mail.qiandu.com   │
    │ Web App :8081     │            │ Mail App :8082    │
    │                   │            │                    │
    │  / (公开)         │            │  / (公开)          │
    │  /private (受保护) │            │  /private (受保护)  │
    │  /cas/callback    │            │  /cas/callback    │
    │  /cas/slo         │            │  /cas/slo         │
    └───────────────────┘            └────────────────────┘
```

### 2.2 组件关系图

```
┌─────────────────────────────────────────────────────────┐
│                     CAS Server                          │
│  ┌──────────┐  ┌───────────┐  ┌──────────┐  ┌────────┐│
│  │ server/  │  │  store/   │  │ ticket/  │  │xmlutil/││
│  │ login    │─▶│ user.go   │  │ Generate │  │response││
│  │ logout   │  │ ticket.go │  │ IsValid  │  │slo     ││
│  │ validate │  │ service.go│  └──────────┘  └────────┘│
│  │ proxy    │  │ schema.go │                            │
│  └──────────┘  └─────┬─────┘                            │
│                      │                                   │
│                   SQLite                                │
└─────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────┐
│                    CAS Client                           │
│  ┌──────────┐  ┌───────────┐  ┌──────────┐            │
│  │ client/  │  │ session/  │  │xmlutil/  │            │
│  │ client.go│─▶│ Store     │  │ParseRes  │            │
│  │ middleware│  │ stIndex   │  │ParseSLO  │            │
│  │ callback │  └───────────┘  └──────────┘            │
│  │ slo.go   │                                          │
│  └──────────┘                                          │
└─────────────────────────────────────────────────────────┘
```

### 2.3 数据流概览

```
浏览器           CAS 客户端应用          CAS 认证服务器          SQLite
 │                   │                       │                   │
 │  GET /private     │                       │                   │
 │──────────────────▶│  无本地 session        │                   │
 │                   │                       │                   │
 │  302 → CAS /login │                       │                   │
 │◀──────────────────│                       │                   │
 │                   │                       │                   │
 │  GET /login       │                       │                   │
 │──────────────────────────────────────────▶│                   │
 │                   │                       │  检查 TGC cookie  │
 │  200 登录表单      │                       │──────────────────▶│
 │◀──────────────────────────────────────────│  查询 TGT        │
 │                   │                       │◀──────────────────│
 │  POST /login      │                       │                   │
 │──────────────────────────────────────────▶│                   │
 │                   │                       │  验证用户         │
 │                   │                       │──────────────────▶│
 │                   │                       │  创建 TGT + ST    │
 │                   │                       │──────────────────▶│
 │                   │                       │◀──────────────────│
 │  302 → callback?ticket=ST-xxx             │                   │
 │◀──────────────────────────────────────────│                   │
 │                   │                       │                   │
 │  GET /callback    │                       │                   │
 │──────────────────▶│  后端验证 ST           │                   │
 │                   │  GET /serviceValidate │                   │
 │                   │──────────────────────▶│                   │
 │                   │                       │  查询+消费 ST     │
 │                   │                       │──────────────────▶│
 │                   │  XML: success + user  │◀──────────────────│
 │                   │◀──────────────────────│                   │
 │  302 → /private   │                       │                   │
 │◀──────────────────│                       │                   │
 │  GET /private     │                       │                   │
 │──────────────────▶│  有效 session         │                   │
 │  200 受保护页面    │                       │                   │
 │◀──────────────────│                       │                   │
```

---

## 3. CAS 协议详解

### 3.1 核心概念

#### 票据类型

| 票据 | 全称 | 格式 | 生命周期 | 存储位置 |
|------|------|------|----------|----------|
| TGT | Ticket Granting Ticket | `TGT-{32char}` | 2 小时 | CAS 服务器 DB |
| TGC | Ticket Granting Cookie | Cookie 值 = TGT ID | 2 小时 | 浏览器 Cookie |
| ST | Service Ticket | `ST-{32char}` | 10 秒 | CAS 服务器 DB（一次性消费后标记） |
| PGT | Proxy Granting Ticket | `PGT-{32char}` | 2 小时 | CAS 服务器 DB（代理模式） |
| PT | Proxy Ticket | `PT-{32char}` | 10 秒 | CAS 服务器 DB（代理模式） |

#### 票据状态机

```
                    Generate()
                        │
                        ▼
                  ┌──────────┐
                  │  Created │
                  │(consumed=0)│
                  └────┬─────┘
                       │
            ┌──────────┼──────────┐
            │          │          │
            ▼          ▼          ▼
     ┌──────────┐ ┌────────┐ ┌────────┐
     │ Consumed │ │Expired │ │Deleted │
     │(consumed=1)│ │(超时)  │ │(logout)│
     └──────────┘ └────────┘ └────────┘
```

- **Created**：票据生成，`consumed=0`
- **Consumed**：ST 被 `/serviceValidate` 验证后，原子性设置 `consumed=1`，防止重放
- **Expired**：`time.Now() > expires_at`，由后台清理协程删除
- **Deleted**：TGT 在 logout 时被显式删除，同时级联删除其所有子 ST

#### 票据关联关系

```
TGT (parent_ticket_id = NULL, service_url = NULL)
 ├── ST-xxx (parent_ticket_id = TGT-xxx, service_url = http://www.qiandu.com:8081/...)
 ├── ST-yyy (parent_ticket_id = TGT-xxx, service_url = http://mail.qiandu.com:8082/...)
 └── ST-zzz (parent_ticket_id = TGT-xxx, service_url = http://www.qiandu.com:8081/...)
```

`parent_ticket_id` 是 SLO 的关键：当 TGT 被销毁时，通过此字段查找所有关联 ST，进而找到所有需要通知的服务。

### 3.2 CAS 端点规范

| 端点 | 方法 | 协议版本 | 请求参数 | 响应格式 |
|------|------|----------|----------|----------|
| `/login` | GET | 1.0/2.0/3.0 | `service` (可选) | HTML 登录表单 / 302 重定向 |
| `/login` | POST | 1.0/2.0/3.0 | `username`, `password`, `service`, `csrf_token` | 302 重定向 |
| `/logout` | GET | 3.0 | `service` (可选) | HTML 登出页面 / 302 重定向 |
| `/validate` | GET | 1.0 | `ticket`, `service` | 纯文本 `yes\nuser` / `no\n\n` |
| `/serviceValidate` | GET | 2.0/3.0 | `ticket`, `service` | XML |
| `/proxy` | GET | 2.0/3.0 | `pgt`, `targetService` | XML |
| `/proxyValidate` | GET | 3.0 | `ticket`, `service` | XML |

---

## 4. SSO 首次登录流程

### 4.1 时序图

```
浏览器              www.qiandu.com:8081          cas.qiandu.com:8443          SQLite
 │                        │                            │                      │
 │ GET /private           │                            │                      │
 │───────────────────────▶│                            │                      │
 │                        │ [无 CAS_SESSION cookie]     │                      │
 │                        │ [RequireAuth 中间件拦截]    │                      │
 │                        │                            │                      │
 │ 302 Location: cas.qiandu.com:8443/login?            │                      │
 │   service=http://www.qiandu.com:8081/               │                      │
 │   cas/callback?redirect=%2Fprivate                  │                      │
 │◀───────────────────────│                            │                      │
 │                        │                            │                      │
 │ GET /login?service=http://www.qiandu.com:8081/      │                      │
 │   cas/callback?redirect=%2Fprivate                  │                      │
 │────────────────────────────────────────────────────▶│                      │
 │                        │                            │ [检查 TGC cookie]    │
 │                        │                            │  → 无 TGC            │
 │                        │                            │                      │
 │                        │                            │ 生成 CSRF token      │
 │                        │                            │ 设置 CAS-CSRF cookie │
 │                        │                            │ (HttpOnly, MaxAge=5m)│
 │                        │                            │                      │
 │ 200 登录表单 HTML       │                            │                      │
 │ (含隐藏字段 service,   │                            │                      │
 │  csrf_token)           │                            │                      │
 │◀────────────────────────────────────────────────────│                      │
 │                        │                            │                      │
 │ POST /login            │                            │                      │
 │ username=admin         │                            │                      │
 │ password=admin123      │                            │                      │
 │ service=http://www...  │                            │                      │
 │ csrf_token=abc123      │                            │                      │
 │────────────────────────────────────────────────────▶│                      │
 │                        │                            │                      │
 │                        │                            │ [① CSRF 验证]         │
 │                        │                            │ CAS-CSRF cookie 值   │
 │                        │                            │ == csrf_token 表单值  │
 │                        │                            │                      │
 │                        │                            │ [② 用户认证]          │
 │                        │                            │ GetUserByUsername───▶│
 │                        │                            │◀──User record        │
 │                        │                            │ bcrypt.CompareHash───▶│
 │                        │                            │◀──password OK         │
 │                        │                            │                      │
 │                        │                            │ [③ 创建 TGT]         │
 │                        │                            │ ticket.Generate(TGT) │
 │                        │                            │ = "TGT-aB3dE7fG..."  │
 │                        │                            │ CreateTicket────────▶│
 │                        │                            │  (type=TGT, TTL=2h)  │
 │                        │                            │◀──TGT record          │
 │                        │                            │                      │
 │                        │                            │ [④ 设置 TGC Cookie]  │
 │                        │                            │ Set-Cookie:          │
 │                        │                            │  TGT=TGT-aB3dE7fG... │
 │                        │                            │  Domain=cas.qiandu.com│
 │                        │                            │  HttpOnly; Path=/    │
 │                        │                            │  MaxAge=7200         │
 │                        │                            │                      │
 │                        │                            │ [⑤ 服务注册验证]      │
 │                        │                            │ GetServiceByURLPrefix│
 │                        │                            │─────────────────────▶│
 │                        │                            │◀──Service record      │
 │                        │                            │                      │
 │                        │                            │ [⑥ 创建 ST]          │
 │                        │                            │ ticket.Generate(ST)  │
 │                        │                            │ = "ST-xK9mN2oP..."   │
 │                        │                            │ CreateTicket────────▶│
 │                        │                            │  (type=ST,           │
 │                        │                            │   parent=TGT-xxx,    │
 │                        │                            │   service=www...,    │
 │                        │                            │   TTL=10s)           │
 │                        │                            │◀──ST record           │
 │                        │                            │                      │
 │ 302 Location: http://www.qiandu.com:8081/           │                      │
 │   cas/callback?redirect=%2Fprivate                  │                      │
 │   &ticket=ST-xK9mN2oP...                           │                      │
 │◀────────────────────────────────────────────────────│                      │
 │                        │                            │                      │
 │ GET /cas/callback?     │                            │                      │
 │   redirect=/private    │                            │                      │
 │   &ticket=ST-xK9mN2oP │                            │                      │
 │───────────────────────▶│                            │                      │
 │                        │ [⑦ 后端验证 ST]             │                      │
 │                        │                            │                      │
 │                        │ GET /serviceValidate?      │                      │
 │                        │   service=http://www...    │                      │
 │                        │   &ticket=ST-xK9mN2oP...   │                      │
 │                        │───────────────────────────▶│                      │
 │                        │                            │ [validateST 逻辑]    │
 │                        │                            │ 1. 格式校验          │
 │                        │                            │ 2. 查询票据 GetTicket│
 │                        │                            │─────────────────────▶│
 │                        │                            │◀──Ticket record      │
 │                        │                            │ 3. 类型=ST ✓         │
 │                        │                            │ 4. consumed=0 ✓      │
 │                        │                            │ 5. 未过期 ✓          │
 │                        │                            │ 6. service 匹配 ✓    │
 │                        │                            │ 7. ConsumeTicket────▶│
 │                        │                            │   (consumed=1)       │
 │                        │                            │ 8. GetUserByID──────▶│
 │                        │                            │◀──username="admin"   │
 │                        │                            │                      │
 │                        │ 200 XML:                   │                      │
 │                        │ <cas:serviceResponse>      │                      │
 │                        │   <cas:authenticationSuccess>│                     │
 │                        │     <cas:user>admin</cas:user>│                   │
 │                        │   </cas:authenticationSuccess>│                   │
 │                        │ </cas:serviceResponse>      │                      │
 │                        │◀───────────────────────────│                      │
 │                        │                            │                      │
 │                        │ [⑧ 创建本地 session]        │                      │
 │                        │ sessions.Create(            │                      │
 │                        │   "admin",                  │                      │
 │                        │   "ST-xK9mN2oP...",         │                      │
 │                        │   TTL=30m)                  │                      │
 │                        │ Set-Cookie:                 │                      │
 │                        │  CAS_SESSION=abc123def...   │                      │
 │                        │  HttpOnly; MaxAge=1800      │                      │
 │                        │                            │                      │
 │ 302 Location: /private │                            │                      │
 │◀───────────────────────│                            │                      │
 │                        │                            │                      │
 │ GET /private           │                            │                      │
 │ (携带 CAS_SESSION)     │                            │                      │
 │───────────────────────▶│                            │                      │
 │                        │ [RequireAuth 检查 session]  │                      │
 │                        │ session 有效 ✓              │                      │
 │                        │ context["cas_user"]="admin" │                      │
 │                        │                            │                      │
 │ 200 受保护页面          │                            │                      │
 │ "Hello, admin!"        │                            │                      │
 │◀───────────────────────│                            │                      │
```

### 4.2 关键代码追踪

#### 步骤 ① — CSRF 验证

文件：`internal/server/login.go`

```go
// POST /login 处理器中的 CSRF 验证
csrfCookie, err := r.Cookie("CAS-CSRF")
if err != nil {
    s.showLoginError(w, service, "Session expired, please try again")
    return
}
csrfForm := r.FormValue("csrf_token")
if csrfCookie.Value != csrfForm {
    s.showLoginError(w, service, "Invalid request")
    return
}
```

CSRF token 在 GET /login 时生成并写入 Cookie 和表单隐藏字段，POST 时比对两者是否一致。

#### 步骤 ② — 用户认证

文件：`internal/store/user.go`

```go
func (u *User) VerifyPassword(password string) bool {
    return bcrypt.CompareHashAndPassword(
        []byte(u.PasswordHash), []byte(password),
    ) == nil
}
```

密码使用 bcrypt 哈希存储，认证时通过恒定时间比较验证。

#### 步骤 ③④ — TGT 创建与 TGC 设置

文件：`internal/server/login.go`

```go
tgtID, err := ticket.Generate(ticket.TypeTGT)
tgt, err := s.store.CreateTicket("TGT", tgtID, user.ID, "", "",
    time.Now().Add(s.cfg.TGTTTL))

http.SetCookie(w, &http.Cookie{
    Name:     TGTCookieName,     // "TGC"
    Value:    tgt.TicketID,      // "TGT-aB3dE7fG..."
    Domain:   s.cfg.Domain,      // "cas.qiandu.com"
    HttpOnly: true,
    Secure:   s.cfg.SecureCookie,
    SameSite: http.SameSiteLaxMode,
    MaxAge:   int(s.cfg.TGTTTL.Seconds()),  // 7200
})
```

TGC Cookie 的 Domain 设为 CAS 服务器域名，浏览器只在该域下发送此 Cookie。

#### 步骤 ⑤⑥ — ST 创建

文件：`internal/server/login.go` — `issueSTAndRedirect()`

```go
svc, err := s.store.GetServiceByURLPrefix(service)  // 前缀匹配
stID, err := ticket.Generate(ticket.TypeST)
s.store.CreateTicket("ST", stID, tgt.UserID, service, tgt.TicketID,
    time.Now().Add(s.cfg.STTTL))  // parent_ticket_id = TGT ID

u, _ := url.Parse(service)
q := u.Query()
q.Set("ticket", stID)
u.RawQuery = q.Encode()
http.Redirect(w, r, u.String(), http.StatusFound)  // 302
```

ST 的 `parent_ticket_id` 指向 TGT，`service_url` 记录目标服务完整 URL。

#### 步骤 ⑦ — ST 验证

文件：`internal/server/validate.go` — `validateST()`

```go
func (s *Server) validateST(stID, service string) (*ticketRef, string, error) {
    // 1. 格式校验
    if !ticket.IsValidFormat(stID, ticket.TypeST) { ... }
    // 2. 数据库查询
    t, err := s.store.GetTicketByTicketID(stID)
    // 3. 类型检查
    if t.TicketType != "ST" { ... }
    // 4. 一次性消费检查
    if t.Consumed { ... }
    // 5. 过期检查
    if time.Now().After(t.ExpiresAt) { ... }
    // 6. service 精确匹配（防跨服务滥用）
    if !t.ServiceURL.Valid || t.ServiceURL.String != service { ... }
    // 7. 原子消费
    s.store.ConsumeTicket(stID)  // consumed: 0 → 1
    // 8. 获取用户名
    user, _ := s.store.GetUserByID(t.UserID)
    return &ticketRef{ID: t.TicketID}, user.Username, nil
}
```

#### 步骤 ⑧ — 本地 session 创建

文件：`internal/client/callback.go`

```go
username := srvResp.Success.User
sess := c.sessions.Create(username, ticketID, c.cfg.SessionTTL)
http.SetCookie(w, &http.Cookie{
    Name:     SessionCookieName,  // "CAS_SESSION"
    Value:    sess.ID,
    HttpOnly: true,
    SameSite: http.SameSiteLaxMode,
    MaxAge:   int(c.cfg.SessionTTL.Seconds()),
})
http.Redirect(w, r, redirect, http.StatusFound)
```

---

## 5. SSO 二次登录流程（已有 TGC）

当用户已在 CAS 服务器完成认证（持有有效 TGC Cookie），访问另一个 CAS 客户端应用时，无需再次输入密码。

### 5.1 时序图

```
浏览器              mail.qiandu.com:8082          cas.qiandu.com:8443          SQLite
 │                        │                            │                      │
 │ GET /private           │                            │                      │
 │───────────────────────▶│                            │                      │
 │                        │ [无 CAS_SESSION cookie]     │                      │
 │                        │ [RequireAuth 中间件拦截]    │                      │
 │                        │                            │                      │
 │ 302 → cas.qiandu.com:8443/login?                   │                      │
 │   service=http://mail.qiandu.com:8082/              │                      │
 │   cas/callback?redirect=%2Fprivate                  │                      │
 │◀───────────────────────│                            │                      │
 │                        │                            │                      │
 │ GET /login?service=http://mail.qiandu.com:8082/     │                      │
 │   cas/callback?redirect=%2Fprivate                  │                      │
 │ (Cookie: TGC=TGT-aB3dE7fG...)                       │                      │
 │────────────────────────────────────────────────────▶│                      │
 │                        │                            │                      │
 │                        │                            │ [loginGet 处理器]     │
 │                        │                            │ 读取 TGC cookie ✓    │
 │                        │                            │                      │
 │                        │                            │ GetTicketByTicketID─▶│
 │                        │                            │◀──TGT record         │
 │                        │                            │ TGT 有效 ✓           │
 │                        │                            │ TGT 未过期 ✓         │
 │                        │                            │                      │
 │                        │                            │ [直接签发 ST，        │
 │                        │                            │  跳过登录表单]        │
 │                        │                            │                      │
 │                        │                            │ GetServiceByURLPrefix│
 │                        │                            │─────────────────────▶│
 │                        │                            │◀──Service record      │
 │                        │                            │                      │
 │                        │                            │ Generate(ST)         │
 │                        │                            │ CreateTicket(ST,     │
 │                        │                            │   parent=TGT-xxx)────▶│
 │                        │                            │◀──ST record           │
 │                        │                            │                      │
 │ 302 Location: http://mail.qiandu.com:8082/          │                      │
 │   cas/callback?redirect=%2Fprivate                  │                      │
 │   &ticket=ST-yK8mN2oP...                           │                      │
 │◀────────────────────────────────────────────────────│                      │
 │                        │                            │                      │
 │ GET /cas/callback?    │                            │                      │
 │   redirect=/private   │                            │                      │
 │   &ticket=ST-yK8mN2oP │                            │                      │
 │───────────────────────▶│                            │                      │
 │                        │ [后端验证 ST，同首次登录]   │                      │
 │                        │───────────────────────────▶│                      │
 │                        │◀── XML: success            │                      │
 │                        │                            │                      │
 │                        │ [创建本地 session]          │                      │
 │ 302 → /private         │                            │                      │
 │◀───────────────────────│                            │                      │
 │                        │                            │                      │
 │ 200 "Hello, admin!"    │                            │                      │
 │ (无需再次输入密码)      │                            │                      │
 │◀───────────────────────│                            │                      │
```

### 5.2 关键代码：TGC 自动认证

文件：`internal/server/login.go` — `loginGet()`

```go
func (s *Server) loginGet(w http.ResponseWriter, r *http.Request) {
    service := r.URL.Query().Get("service")

    // 检查 TGC Cookie
    if cookie, err := r.Cookie(TGTCookieName); err == nil {
        tgt, err := s.store.GetTicketByTicketID(cookie.Value)
        if err == nil && tgt != nil && !tgt.Consumed && time.Now().Before(tgt.ExpiresAt) {
            // TGT 有效 → 直接签发 ST，跳过登录表单
            s.issueSTAndRedirect(w, r, tgt, service)
            return
        }
    }

    // 无有效 TGC → 显示登录表单
    // ...
}
```

**关键点**：只要 TGC Cookie 存在且对应 TGT 未过期，用户就永远不会再看到登录表单。这是 SSO 的核心体验。

---

## 6. 单点登出（SLO）流程

### 6.1 时序图

```
浏览器         cas.qiandu.com:8443    www.qiandu.com:8081    mail.qiandu.com:8082    SQLite
 │                    │                       │                      │              │
 │ GET /logout        │                       │                      │              │
 │ (Cookie: TGC=...)  │                       │                      │              │
 │───────────────────▶│                       │                      │              │
 │                    │                       │                      │              │
 │                    │ [读取 TGC cookie]      │                      │              │
 │                    │ GetTicketByTicketID───▶│                      │              │
 │                    │◀──TGT record           │                      │              │
 │                    │                       │                      │              │
 │                    │ [查找所有子 ST]         │                      │              │
 │                    │ GetSTsByParentTGT────▶│                      │              │
 │                    │◀──[ST-www, ST-mail]    │                      │              │
 │                    │                       │                      │              │
 │                    │ [① SLO 通知 - www]     │                      │              │
 │                    │ POST /cas/slo          │                      │              │
 │                    │ Content-Type: text/xml │                      │              │
 │                    │ Body:                  │                      │              │
 │                    │ <samlp:LogoutRequest>  │                      │              │
 │                    │   <samlp:SessionIndex> │                      │              │
 │                    │     ST-www-xxx         │                      │              │
 │                    │   </samlp:SessionIndex>│                      │              │
 │                    │ </samlp:LogoutRequest> │                      │              │
 │                    │──────────────────────▶│                      │              │
 │                    │                       │                      │              │
 │                    │                       │ [解析 LogoutRequest]  │              │
 │                    │                       │ sessionIndex="ST-www" │              │
 │                    │                       │ sessions.DeleteByST() │              │
 │                    │                       │  → 销毁本地 session   │              │
 │                    │                       │                      │              │
 │                    │ 200 OK                │                      │              │
 │                    │◀──────────────────────│                      │              │
 │                    │                       │                      │              │
 │                    │ [② SLO 通知 - mail]    │                      │              │
 │                    │ POST /cas/slo          │                      │              │
 │                    │ Body: (SessionIndex=   │                      │              │
 │                    │   ST-mail-yyy)         │                      │              │
 │                    │─────────────────────────────────────────────▶│              │
 │                    │                       │                      │              │
 │                    │                       │  [销毁本地 session]   │              │
 │                    │ 200 OK                │                      │              │
 │                    │◀─────────────────────────────────────────────│              │
 │                    │                       │                      │              │
 │                    │ [③ 删除 TGT 和子 ST]    │                      │              │
 │                    │ DeleteTicket(TGT)────▶│                      │              │
 │                    │ DeleteTicket(ST-www)─▶│                      │              │
 │                    │ DeleteTicket(ST-mail)▶│                      │              │
 │                    │                       │                      │              │
 │                    │ [④ 清除 TGC Cookie]    │                      │              │
 │                    │ Set-Cookie: TGC=;     │                      │              │
 │                    │   MaxAge=-1           │                      │              │
 │                    │                       │                      │              │
 │ 200 登出确认页面    │                       │                      │              │
 │◀───────────────────│                       │                      │              │
```

### 6.2 关键代码

#### SLO 通知发送

文件：`internal/server/logout.go` — `sendSLONotification()`

```go
func (s *Server) sendSLONotification(tgtTicketID string) {
    sts, _ := s.store.GetSTsByParentTGT(tgtTicketID)

    seen := make(map[string]bool)  // 去重：同一服务只通知一次
    for _, st := range sts {
        if !st.ServiceURL.Valid || seen[st.ServiceURL.String] {
            continue
        }
        seen[st.ServiceURL.String] = true

        svc, _ := s.store.GetServiceByURL(st.ServiceURL.String)
        // 查找注册服务获取 SLO URL
        // 注意：这里用精确匹配，而注册的 URL 是基础 URL
        // 所以需要用 GetServiceByURLPrefix 才能正确匹配
        body, _ := xmlutil.BuildLogoutRequestXML(st.TicketID)

        client := &http.Client{Timeout: 5 * time.Second}
        resp, _ := client.Post(svc.SLOURL, "text/xml", bytes.NewReader(body))
        resp.Body.Close()
    }
}
```

#### 客户端 SLO 接收

文件：`internal/client/slo.go`

```go
func (c *Client) SLOHandler() http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        body, _ := io.ReadAll(r.Body)
        sessionIndex, _ := xmlutil.ParseLogoutRequest(body)
        // sessionIndex = ST ticket ID
        c.sessions.DeleteByST(sessionIndex)  // 通过 ST 反向索引销毁 session
        w.WriteHeader(http.StatusOK)
    })
}
```

#### ST 反向索引

文件：`internal/session/session.go`

```go
type Store struct {
    mu       sync.RWMutex
    sessions map[string]*Session  // sessionID → Session
    stIndex  map[string]string    // ST → sessionID（SLO 反向查找）
}

func (s *Store) DeleteByST(st string) {
    s.mu.Lock()
    defer s.mu.Unlock()
    sessionID, ok := s.stIndex[st]  // O(1) 查找
    if !ok { return }
    delete(s.sessions, sessionID)
    delete(s.stIndex, st)
}
```

`stIndex` 是 SLO 工作的关键数据结构：当 CAS 服务器发送包含 ST 的 SLO 通知时，客户端通过此映射 O(1) 找到并销毁对应的本地 session。

---

## 7. CAS 服务器实现

### 7.1 服务器结构体

文件：`internal/server/server.go`

```go
type Server struct {
    cfg       *Config              // 配置
    store     *store.Store         // SQLite 存储层
    templates *template.Template   // HTML 模板
    mux       *http.ServeMux       // 路由器
}
```

### 7.2 路由注册

```go
func (s *Server) registerRoutes() {
    s.mux.HandleFunc("/", s.rootHandler)              // → 302 /login
    s.mux.HandleFunc("/login", s.loginHandler)        // GET+POST
    s.mux.HandleFunc("/logout", s.logoutHandler)      // GET
    s.mux.HandleFunc("/validate", s.validateHandler)  // GET (CAS 1.0)
    s.mux.HandleFunc("/serviceValidate", s.serviceValidateHandler)  // GET (CAS 2.0/3.0)
    s.mux.HandleFunc("/proxy", s.proxyHandler)        // GET (占位)
    s.mux.HandleFunc("/proxyValidate", s.proxyValidateHandler)  // GET
}
```

### 7.3 Login Handler 详解

文件：`internal/server/login.go`

#### `loginHandler` — 入口分发

```go
func (s *Server) loginHandler(w http.ResponseWriter, r *http.Request) {
    if r.Method == http.MethodGet {
        s.loginGet(w, r)
        return
    }
    s.loginPost(w, r)
}
```

#### `loginGet` — GET /login 处理逻辑

```
GET /login?service=...
    │
    ├── 读取 TGC Cookie
    │   ├── 无 TGC → 显示登录表单
    │   └── 有 TGC → 查询 TGT
    │       ├── TGT 无效/已消费/已过期 → 显示登录表单
    │       └── TGT 有效 → issueSTAndRedirect()（跳过登录）
    │
    └── 显示登录表单
        ├── 生成 CSRF token (32 bytes hex)
        ├── 设置 CAS-CSRF Cookie (HttpOnly, MaxAge=5m)
        └── 渲染 login.html (含 service, csrf_token 隐藏字段)
```

#### `loginPost` — POST /login 处理逻辑

```
POST /login
    │
    ├── 解析表单 (username, password, service, csrf_token)
    │
    ├── CSRF 验证
    │   ├── CAS-CSRF cookie 值 ≠ csrf_token 表单值 → 错误页面
    │   └── 匹配 → 继续
    │
    ├── 用户认证
    │   ├── GetUserByUsername → nil → "Invalid username or password"
    │   └── VerifyPassword → false → "Invalid username or password"
    │
    ├── 创建 TGT
    │   ├── ticket.Generate(TypeTGT) → "TGT-xxx"
    │   └── store.CreateTicket("TGT", ..., TTL=2h)
    │
    ├── 设置 TGC Cookie
    │   └── Name=TGC, Domain=cas.qiandu.com, HttpOnly, MaxAge=7200
    │
    └── issueSTAndRedirect()
        ├── service="" → 显示登录成功页面
        ├── GetServiceByURLPrefix → nil → "Service not registered"
        ├── ticket.Generate(TypeST) → "ST-yyy"
        ├── store.CreateTicket("ST", ..., parent=TGT, TTL=10s)
        └── 302 → service?ticket=ST-yyy
```

### 7.4 Logout Handler 详解

文件：`internal/server/logout.go`

```
GET /logout[?service=...]
    │
    ├── 读取 TGC Cookie
    │   ├── 无 TGC → 显示登出页面
    │   └── 有 TGC → 查询 TGT
    │       ├── TGT 不存在 → 清除 TGC，显示登出页面
    │       └── TGT 存在 → 继续
    │
    ├── sendSLONotification(tgtID)
    │   ├── GetSTsByParentTGT(tgtID) → [ST-1, ST-2, ...]
    │   └── 对每个去重后的 service URL：
    │       ├── GetServiceByURL → slo_url
    │       ├── BuildLogoutRequestXML(st.TicketID)
    │       └── POST slo_url (Content-Type: text/xml, Timeout=5s)
    │
    ├── DeleteTicket(TGT)
    ├── DeleteTicket(ST-1), DeleteTicket(ST-2), ...
    │
    ├── 清除 TGC Cookie (MaxAge=-1)
    │
    └── service 参数存在 → 302 重定向
        └── service 参数不存在 → 显示登出页面
```

### 7.5 Validate Handler 详解

文件：`internal/server/validate.go`

#### `/validate` — CAS 1.0 纯文本响应

```
GET /validate?ticket=ST-xxx&service=...
    │
    ├── ticket 或 service 为空 → "no\n\n"
    └── validateST(ticket, service)
        ├── 失败 → "no\n\n"
        └── 成功 → "yes\n{username}\n"
```

#### `/serviceValidate` — CAS 2.0/3.0 XML 响应

```
GET /serviceValidate?ticket=ST-xxx&service=...
    │
    ├── ticket 为空 → XML failure (INVALID_REQUEST)
    ├── service 为空 → XML failure (INVALID_REQUEST)
    └── validateST(ticket, service)
        ├── 失败 → XML failure (INVALID_TICKET + 错误原因)
        └── 成功 → XML success (含 username)
```

#### `validateST` — 核心 ST 验证逻辑

```
validateST(stID, service) → (*ticketRef, username, error)
    │
    ├── 1. 格式校验: IsValidFormat(stID, TypeST)
    │   └── 不匹配 → error("invalid ticket format")
    │
    ├── 2. 数据库查询: GetTicketByTicketID(stID)
    │   └── 不存在 → error("ticket not found")
    │
    ├── 3. 类型检查: ticket_type == "ST"
    │   └── 不匹配 → error("ticket is not a service ticket")
    │
    ├── 4. 消费检查: consumed == 0
    │   └── 已消费 → error("ticket has already been used")
    │
    ├── 5. 过期检查: time.Now() < expires_at
    │   └── 已过期 → error("ticket has expired")
    │
    ├── 6. service 精确匹配: ticket.service_url == service 参数
    │   └── 不匹配 → error("ticket does not match service")
    │
    ├── 7. 原子消费: ConsumeTicket(stID) → consumed: 0 → 1
    │   └── 并发冲突 → error("failed to consume ticket")
    │
    └── 8. 获取用户名: GetUserByID(ticket.user_id) → username
```

---

## 8. CAS 客户端实现

### 8.1 Client 结构体

文件：`internal/client/client.go`

```go
type Config struct {
    CASServerURL string        // CAS 服务器地址
    ServiceURL   string        // 本服务地址
    SessionTTL   time.Duration // 本地 session 有效期（默认 30m）
}

type Client struct {
    cfg      *Config
    sessions *session.Store  // 内存 session 存储（含 ST 反向索引）
}
```

### 8.2 RequireAuth 中间件

文件：`internal/client/middleware.go`

```
RequireAuth(next http.Handler) → http.Handler

请求进入
    │
    ├── 读取 CAS_SESSION Cookie
    │   ├── 无 Cookie → 302 重定向到 CAS /login
    │   └── 有 Cookie → sessions.Get(cookie.Value)
    │       ├── session 无效/过期 → 302 重定向到 CAS /login
    │       └── session 有效 → 注入 username 到 context
    │           └── next.ServeHTTP()
    │
    └── 重定向 URL 构造：
        callbackURL = {ServiceURL}/cas/callback?redirect={原始路径}
        loginURL = {CASServerURL}/login?service={URL编码(callbackURL)}
```

关键函数签名：

```go
func (c *Client) RequireAuth(next http.Handler) http.Handler
func GetUsername(r *http.Request) string  // 从 context 提取用户名
```

### 8.3 Callback Handler

文件：`internal/client/callback.go`

```
GET /cas/callback?ticket=ST-xxx&redirect=/private

    │
    ├── 读取 ticket 和 redirect 参数
    │
    ├── 构造 service URL（必须与 ST 创建时的 service 一致）
    │   serviceURL = {ServiceURL}/cas/callback?redirect={URL编码(redirect)}
    │
    ├── 后端验证 ST
    │   GET {CASServerURL}/serviceValidate?service=...&ticket=...
    │   │
    │   ├── HTTP 请求失败 → 502 Bad Gateway
    │   ├── XML 解析失败 → 500 Internal Error
    │   ├── Failure 响应 → 401 Unauthorized
    │   └── Success 响应 → 提取 username
    │
    ├── 创建本地 session
    │   sessions.Create(username, ticketID, TTL)
    │
    ├── 设置 session Cookie
    │   CAS_SESSION={sessionID}; HttpOnly; MaxAge=1800
    │
    └── 302 重定向到 redirect 参数（默认 /）
```

### 8.4 SLO Handler

文件：`internal/client/slo.go`

```
POST /cas/slo
Content-Type: text/xml

Body: <samlp:LogoutRequest>
        <samlp:SessionIndex>ST-xxx</samlp:SessionIndex>
      </samlp:LogoutRequest>

    │
    ├── 仅接受 POST 方法
    ├── 读取请求体
    ├── 解析 SAML LogoutRequest → 提取 SessionIndex (= ST ID)
    ├── sessions.DeleteByST(sessionIndex)  // 通过 ST 反向索引销毁 session
    └── 200 OK
```

### 8.5 客户端路由挂载示例

文件：`cmd/webapp/main.go`

```go
mux.HandleFunc("/", publicHandler)                       // 公开页面
mux.Handle("/private", c.RequireAuth(protectedHandler))  // 受保护页面
mux.Handle("/cas/callback", c.CallbackHandler())         // CAS 回调
mux.Handle("/cas/slo", c.SLOHandler())                   // SLO 接收
mux.HandleFunc("/logout", localLogoutHandler)            // 本地登出 → CAS 登出
```

---

## 9. 数据存储层

### 9.1 SQLite Schema

文件：`internal/store/schema.go`

```sql
-- 已注册的 CAS 客户端服务
CREATE TABLE IF NOT EXISTS services (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    url        TEXT    NOT NULL UNIQUE,   -- 基础 URL，如 http://www.qiandu.com:8081
    name       TEXT    NOT NULL,          -- 显示名称
    slo_url    TEXT    NOT NULL,          -- SLO 回调 URL，如 http://www.qiandu.com:8081/cas/slo
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- 用户
CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT    NOT NULL UNIQUE,
    password_hash TEXT    NOT NULL,       -- bcrypt 哈希
    created_at    TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- 票据（TGT, ST, PGT, PT 统一存储）
CREATE TABLE IF NOT EXISTS tickets (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    ticket_id        TEXT    NOT NULL UNIQUE,                     -- 如 "TGT-aB3dE7fG..."
    ticket_type      TEXT    NOT NULL CHECK(ticket_type IN ('TGT','ST','PGT','PT')),
    user_id          INTEGER NOT NULL REFERENCES users(id),
    service_url      TEXT,                                          -- ST/PT 绑定的服务 URL
    parent_ticket_id TEXT    REFERENCES tickets(ticket_id),       -- ST → TGT 关联
    created_at       TEXT    NOT NULL DEFAULT (datetime('now')),
    expires_at       TEXT    NOT NULL,                            -- 过期时间
    consumed         INTEGER NOT NULL DEFAULT 0,                  -- 0=有效, 1=已消费
    consumed_at      TEXT                                         -- 消费时间
);

CREATE INDEX IF NOT EXISTS idx_tickets_ticket_id ON tickets(ticket_id);
CREATE INDEX IF NOT EXISTS idx_tickets_parent    ON tickets(parent_ticket_id);
CREATE INDEX IF NOT EXISTS idx_tickets_user_id   ON tickets(user_id);
```

### 9.2 Schema 设计要点

| 设计决策 | 说明 |
|---------|------|
| `parent_ticket_id` | ST 链接到 TGT，是 SLO 的基础；查询 `WHERE parent_ticket_id = ?` 找到所有子 ST |
| `consumed` 标记 | 不删除票据，标记已消费，保留审计记录，防止重放攻击 |
| `ticket_type` CHECK | 数据库层约束票据类型，防止非法值 |
| 单表存储 | 四种票据类型统一存储，通过 `ticket_type` 和 `parent_ticket_id` 区分 |
| RFC 3339 时间戳 | `datetime('now')` 生成，与 Go `time.Time` 互转 |

### 9.3 CRUD 接口

#### Store 连接管理

文件：`internal/store/store.go`

```go
func New(dbPath string) (*Store, error)   // 打开 SQLite，建表，返回 Store
func (s *Store) Close() error              // 关闭连接
```

**SQLite 并发策略**：`db.SetMaxOpenConns(1)` 序列化所有写入操作，读操作可并发（SQLite WAL 模式下）。

#### User CRUD

文件：`internal/store/user.go`

| 方法 | 签名 | 说明 |
|------|------|------|
| Create | `CreateUser(username, password string) (*User, error)` | 密码自动 bcrypt 哈希 |
| Read | `GetUserByUsername(username string) (*User, error)` | 返回 nil 表示不存在 |
| Read | `GetUserByID(id int64) (*User, error)` | 返回 nil 表示不存在 |
| Verify | `VerifyPassword(password string) bool` | bcrypt 恒定时间比较 |

#### Ticket CRUD

文件：`internal/store/ticket.go`

| 方法 | 签名 | 说明 |
|------|------|------|
| Create | `CreateTicket(ticketType, ticketID string, userID int64, serviceURL, parentTicketID string, expiresAt time.Time) (*Ticket, error)` | 创建任意类型票据 |
| Read | `GetTicketByTicketID(ticketID string) (*Ticket, error)` | 按 ticket_id 查询 |
| Update | `ConsumeTicket(ticketID string) error` | 原子消费：`consumed: 0 → 1` |
| Delete | `DeleteTicket(ticketID string) error` | 物理删除（logout 用） |
| Read | `GetSTsByParentTGT(tgtTicketID string) ([]*Ticket, error)` | SLO：查找 TGT 下所有 ST |
| Delete | `CleanExpiredTickets() error` | 清理过期票据 |

#### Service CRUD

文件：`internal/store/service.go`

| 方法 | 签名 | 说明 |
|------|------|------|
| Create | `CreateService(url, name, sloURL string) (*Service, error)` | 注册服务 |
| Read | `GetServiceByURL(url string) (*Service, error)` | 精确匹配 |
| Read | `GetServiceByURLPrefix(rawURL string) (*Service, error)` | **前缀匹配**：callback URL 匹配基础 URL |
| Read | `ListServices() ([]*Service, error)` | 列出所有服务 |

**前缀匹配设计**：CAS 客户端重定向到 `/login?service=http://www.qiandu.com:8081/cas/callback?redirect=%2Fprivate`，此 URL 包含路径和查询参数。注册的服务基础 URL 为 `http://www.qiandu.com:8081`，无法精确匹配。`GetServiceByURLPrefix` 遍历所有注册服务，检查 `strings.HasPrefix(rawURL, svc.URL)`。

---

## 10. 票据系统

### 10.1 ID 生成算法

文件：`internal/ticket/ticket.go`

```go
func Generate(t Type) (string, error) {
    b := make([]byte, 32)               // 32 字节 = 256 位随机数
    rand.Read(b)                          // crypto/rand 密码学安全随机数
    return t.Prefix() + base64.RawURLEncoding.EncodeToString(b), nil
}
```

**格式**：`{TYPE}-{base64url(32 bytes)}`

示例：`TGT-aB3dE7fG9hJ2kL5mN8oP1qR4sT7uW0xY`

| 特性 | 值 |
|------|-----|
| 熵 | 256 位 |
| 编码 | URL-safe Base64（无 padding） |
| 碰撞概率 | 2^-128（生日攻击边界） |
| 随机源 | `crypto/rand`（OS CSPRNG） |

### 10.2 格式校验

```go
var ticketPattern = regexp.MustCompile(`^(TGT|ST|PGT|PT)-[A-Za-z0-9+/=_-]+$`)

func IsValidFormat(ticketID string, expectedType Type) bool {
    if !ticketPattern.MatchString(ticketID) { return false }
    prefix := expectedType.Prefix()
    return len(ticketID) > len(prefix) && ticketID[:len(prefix)] == prefix
}
```

### 10.3 票据生命周期

```
                  CreateTicket()
                       │
                       ▼
                ┌──────────────┐
                │   Valid      │
                │ consumed = 0 │
                │ time < exp   │
                └──────┬───────┘
                       │
           ┌───────────┼───────────┐
           │           │           │
           ▼           ▼           ▼
    ┌────────────┐ ┌─────────┐ ┌──────────┐
    │  Consumed  │ │ Expired │ │  Deleted │
    │ consumed=1 │ │ time>exp│ │ (DELETE) │
    └────────────┘ └─────────┘ └──────────┘
```

| 票据类型 | 有效期 | 创建时机 | 销毁时机 |
|---------|--------|---------|---------|
| TGT | 2h | POST /login 认证成功 | GET /logout |
| ST | 10s | issueSTAndRedirect() | /serviceValidate 消费 或 超时清理 |
| PGT | 2h | 未实现 | — |
| PT | 10s | 未实现 | — |

### 10.4 过期清理

文件：`internal/server/server.go`

```go
func (s *Server) cleanupLoop() {
    ticker := time.NewTicker(60 * time.Second)
    defer ticker.Stop()
    for range ticker.C {
        s.store.CleanExpiredTickets()
        // SQL: DELETE FROM tickets WHERE expires_at < now
    }
}
```

每 60 秒执行一次，删除所有 `expires_at < NOW()` 的票据记录。

---

## 11. Session 管理

### 11.1 服务端 Session（CAS 服务器）

CAS 服务器不维护独立的 session 存储，而是通过 TGT + TGC Cookie 实现有状态会话：

| 组成 | 存储位置 | 作用 |
|------|---------|------|
| TGT 记录 | SQLite `tickets` 表 | 服务端会话凭证，关联 user_id |
| TGC Cookie | 浏览器 | 携带 TGT ID，仅发往 `cas.qiandu.com` 域 |

#### TGC Cookie 属性

| 属性 | 值 | 说明 |
|------|-----|------|
| Name | `TGC` | 固定名称 |
| Value | `TGT-{32char}` | 等于 TGT 的 ticket_id |
| Domain | `cas.qiandu.com` | 限制 Cookie 发送范围 |
| Path | `/` | 全路径 |
| HttpOnly | `true` | JavaScript 无法读取 |
| Secure | 生产 `true`，开发 `false` | 需要 HTTPS |
| SameSite | `Lax` | 防 CSRF |
| MaxAge | `7200` (2h) | 与 TGT TTL 同步 |

### 11.2 客户端 Session（CAS 客户端应用）

文件：`internal/session/session.go`

CAS 客户端使用内存 session 存储，核心是 **ST 反向索引**：

```go
type Store struct {
    mu       sync.RWMutex
    sessions map[string]*Session  // sessionID → Session
    stIndex  map[string]string    // ST ticket ID → sessionID
}

type Session struct {
    ID        string    // 16 bytes hex = 32 字符
    User      string    // 认证用户名
    ST        string    // 创建此 session 的 ST（SLO 反向查找键）
    CreatedAt time.Time
    ExpiresAt time.Time
}
```

#### 操作说明

| 操作 | 方法 | 说明 |
|------|------|------|
| 创建 | `Create(username, st, ttl)` | 同时写入 sessions 和 stIndex |
| 查询 | `Get(sessionID)` | 返回 nil 表示无效/过期 |
| 按 ST 查询 | `GetByST(st)` | SLO 时使用 |
| 删除 | `Delete(sessionID)` | 同时清理 stIndex |
| 按 ST 删除 | `DeleteByST(st)` | **SLO 核心操作**：O(1) 销毁 session |

#### 并发安全

所有操作通过 `sync.RWMutex` 保护：
- 读操作：`RLock()` / `RUnlock()`
- 写操作：`Lock()` / `Unlock()`

### 11.3 Session Cookie 属性

| 属性 | 值 | 说明 |
|------|-----|------|
| Name | `CAS_SESSION` | 固定名称 |
| Value | 32 字符 hex | session.ID |
| Path | `/` | 全路径 |
| HttpOnly | `true` | JavaScript 无法读取 |
| SameSite | `Lax` | 防 CSRF |
| MaxAge | `1800` (30m) | 与 SessionTTL 同步 |

---

## 12. XML 协议层

### 12.1 CAS XML 响应格式

#### 成功响应

```xml
<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>admin</cas:user>
  </cas:authenticationSuccess>
</cas:serviceResponse>
```

#### 失败响应

```xml
<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationFailure code="INVALID_TICKET">
    ticket has expired
  </cas:authenticationFailure>
</cas:serviceResponse>
```

#### 代理成功响应

```xml
<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>admin</cas:user>
    <cas:proxyGrantingTicket>PGT-xxx</cas:proxyGrantingTicket>
  </cas:authenticationSuccess>
</cas:serviceResponse>
```

### 12.2 SAML SLO 格式

#### LogoutRequest（CAS → 客户端）

```xml
<?xml version="1.0" encoding="UTF-8"?>
<samlp:LogoutRequest>
  <samlp:SessionIndex>ST-xK9mN2oP...</samlp:SessionIndex>
</samlp:LogoutRequest>
```

### 12.3 Go encoding/xml 命名空间陷阱

**问题描述**：最初使用 Go 标准库 `encoding/xml` 的 struct tag `xml:"cas:serviceResponse"` 来生成 CAS XML 响应。这在 marshal 时可以输出 `<cas:serviceResponse>`，但**不会声明 `xmlns:cas` 命名空间**，产生的 XML 是：

```xml
<cas:serviceResponse>  <!-- 无命名空间声明，技术上不合法 -->
  <cas:authenticationSuccess>
    <cas:user>admin</cas:user>
  </cas:authenticationSuccess>
</cas:serviceResponse>
```

当客户端使用 `xml.Unmarshal` 解析此 XML 时，Go 的 XML 解析器将 `cas:` 解释为命名空间前缀，把元素解析为 `{Space: "cas", Local: "serviceResponse"}`，但 struct tag 期望的本地名是 `cas:serviceResponse`，导致**匹配失败**：

```
expected element type <cas:serviceResponse> but have <serviceResponse>
```

**解决方案**：

1. **生成 XML**：改用 `fmt.Sprintf` 直接构建标准 CAS XML 字符串，确保包含 `xmlns:cas="http://www.yale.edu/tp/cas"` 声明
2. **解析 XML**：先 strip 掉 `cas:` 前缀（`strings.ReplaceAll`），再用 `encoding/xml` 的简单 struct tag 匹配

文件：`internal/xmlutil/response.go`

```go
// 生成：使用 fmt.Sprintf 构建 XML
func ServiceValidateSuccessXML(username string, proxies []string) ([]byte, error) {
    xml := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>%s</cas:user>
  </cas:authenticationSuccess>
</cas:serviceResponse>`, xmlEscape(username))
    return []byte(xml), nil
}

// 解析：strip cas: 前缀后用 encoding/xml
func ParseServiceValidateResponse(data []byte) (*ServiceResponse, error) {
    normalized := strings.ReplaceAll(string(data), "<cas:", "<")
    normalized = strings.ReplaceAll(normalized, "</cas:", "</")

    type xmlResponse struct {
        XMLName xml.Name    `xml:"serviceResponse"`
        Success *xmlSuccess `xml:"authenticationSuccess"`
        Failure *xmlFailure `xml:"authenticationFailure"`
    }
    // ...
}
```

**经验教训**：Go 的 `encoding/xml` 对 XML 命名空间的支持与标准 CAS 协议的 `cas:` 前缀用法不兼容。在需要精确控制 XML 输出的场景下，字符串模板比 `encoding/xml` 更可靠。

---

## 13. 安全机制

### 13.1 CSRF 防护（双提交 Cookie 模式）

文件：`internal/server/login.go`

```
GET /login:
    1. 生成 CSRF token: crypto/rand → 32 bytes → hex (64 字符)
    2. 写入 Cookie: CAS-CSRF={token}; HttpOnly; MaxAge=300
    3. 注入表单: <input type="hidden" name="csrf_token" value="{token}">

POST /login:
    1. 读取 CAS-CSRF Cookie 值
    2. 读取 csrf_token 表单字段
    3. 比对: cookie_value == form_value
    4. 不匹配 → 拒绝请求
```

**防御原理**：攻击者无法读取跨域 HttpOnly Cookie，因此无法在伪造请求中提交正确的 csrf_token 值。

### 13.2 密码安全

文件：`internal/store/user.go`

```go
// 存储时自动哈希
func (s *Store) CreateUser(username, password string) (*User, error) {
    hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
    // ...
}

// 验证时恒定时间比较
func (u *User) VerifyPassword(password string) bool {
    return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) == nil
}
```

| 特性 | 说明 |
|------|------|
| 算法 | bcrypt (Blowfish) |
| Cost | `bcrypt.DefaultCost` (= 10) |
| 盐 | bcrypt 自动生成，每用户独立 |
| 时序攻击 | `CompareHashAndPassword` 恒定时间 |

### 13.3 ST 一次性消费

文件：`internal/store/ticket.go`

```go
func (s *Store) ConsumeTicket(ticketID string) error {
    result, err := s.db.Exec(
        "UPDATE tickets SET consumed = 1, consumed_at = ? WHERE ticket_id = ? AND consumed = 0",
        now, ticketID,
    )
    n, _ := result.RowsAffected()
    if n == 0 {
        return fmt.Errorf("ticket already consumed or not found")
    }
    return nil
}
```

`WHERE consumed = 0` 确保原子性：即使并发请求同时尝试消费同一 ST，只有一个会成功（`RowsAffected() == 1`）。

### 13.4 Service URL 精确匹配

文件：`internal/server/validate.go`

```go
// ST 验证时的 service URL 检查
if !t.ServiceURL.Valid || t.ServiceURL.String != service {
    return nil, "", fmt.Errorf("ticket does not match service")
}
```

**防御场景**：假设攻击者获取了一个为 `www.qiandu.com` 签发的 ST，尝试在 `mail.qiandu.com` 的 callback 中使用。由于 ST 的 `service_url` 不匹配 `mail.qiandu.com` 的 callback URL，验证将失败。

### 13.5 Cookie 安全属性

| Cookie | HttpOnly | Secure | SameSite | Domain |
|--------|----------|--------|----------|--------|
| TGC | ✓ | 生产 ✓ | Lax | cas.qiandu.com |
| CAS-CSRF | ✓ | — | Lax | — |
| CAS_SESSION | ✓ | — | Lax | — |

- **HttpOnly**：防止 XSS 窃取 Cookie
- **Secure**：生产环境强制 HTTPS 传输
- **SameSite=Lax**：防止跨站请求伪造（顶级导航允许，跨站 POST 阻止）
- **Domain=cas.qiandu.com**：TGC 仅发送到 CAS 服务器域

---

## 14. 部署指南

### 14.1 本地开发环境

#### 1. 配置 DNS 解析

```bash
sudo sh -c 'echo "127.0.0.1 cas.qiandu.com www.qiandu.com mail.qiandu.com" >> /etc/hosts'
```

#### 2. 构建

```bash
./scripts/setup.sh
# 或手动：
go build -o bin/casserver ./cmd/casserver
go build -o bin/webapp ./cmd/webapp
go build -o bin/mailapp ./cmd/mailapp
```

#### 3. 启动三个服务

```bash
# 终端 1：CAS 服务器
go run ./cmd/casserver

# 终端 2：WWW 应用
go run ./cmd/webapp

# 终端 3：Mail 应用
go run ./cmd/mailapp
```

#### 4. 验证 SSO 流程

1. 访问 http://www.qiandu.com:8081/private → 被 CAS 重定向 → 输入 admin/admin123 → 回到 www
2. 访问 http://mail.qiandu.com:8082/private → 无感登录（TGC 有效）
3. 访问 http://cas.qiandu.com:8443/logout → 两端都登出
4. 再次访问 www → 需要重新登录

### 14.2 种子数据

文件：`cmd/casserver/main.go`

CAS 服务器启动时自动创建：

| 类型 | 数据 |
|------|------|
| 用户 | `admin` / `admin123`，`zhangsan` / `123456` |
| 服务 | `http://www.qiandu.com:8081` (SLO: `/cas/slo`) |
| 服务 | `http://mail.qiandu.com:8082` (SLO: `/cas/slo`) |

> 注意：重复启动时 `CreateUser` / `CreateService` 会因 UNIQUE 约束跳过，不会重复创建。

### 14.3 生产环境注意事项

| 项目 | 开发环境 | 生产环境 |
|------|---------|---------|
| HTTPS | 不需要（SecureCookie=false） | **必须**（SecureCookie=true） |
| 域名 | /etc/hosts 模拟 | 真实 DNS + 证书 |
| SecureCookie | false | **true**（TGC Cookie 需 HTTPS） |
| 数据库路径 | `./data/cas.db` | 持久化存储路径 |
| ST TTL | 10s | 建议 10s（不宜过长） |
| TGT TTL | 2h | 按安全策略调整 |
| Session TTL | 30m | 按业务需求调整 |
| SLO 超时 | 5s | 按网络状况调整 |
| 进程管理 | 手动启动 | systemd / supervisor / Docker |
| 日志 | stdout | 结构化日志 + 日志轮转 |

---

## 15. API 参考

### 15.1 CAS 服务器端点

#### `GET /login`

| 参数 | 必填 | 说明 |
|------|------|------|
| `service` | 否 | 认证成功后重定向的服务 URL |

**行为**：
- 有有效 TGC → 302 重定向到 `service?ticket=ST-xxx`
- 无 TGC → 200 登录表单 HTML

#### `POST /login`

| 参数 | 必填 | 说明 |
|------|------|------|
| `username` | 是 | 用户名 |
| `password` | 是 | 密码 |
| `service` | 否 | 目标服务 URL |
| `csrf_token` | 是 | CSRF 令牌 |

**成功响应**：302 重定向到 `service?ticket=ST-xxx`

**失败响应**：200 登录表单（含错误消息）

#### `GET /logout`

| 参数 | 必填 | 说明 |
|------|------|------|
| `service` | 否 | 登出后重定向的 URL |

**行为**：销毁 TGT + 子 ST，发送 SLO 通知，清除 TGC Cookie

**响应**：200 登出确认页面 或 302 重定向

#### `GET /validate`（CAS 1.0）

| 参数 | 必填 | 说明 |
|------|------|------|
| `ticket` | 是 | Service Ticket ID |
| `service` | 是 | 服务 URL |

**成功响应**：
```
yes
admin
```

**失败响应**：
```
no

```

#### `GET /serviceValidate`（CAS 2.0/3.0）

| 参数 | 必填 | 说明 |
|------|------|------|
| `ticket` | 是 | Service Ticket ID |
| `service` | 是 | 服务 URL（必须与 ST 创建时的 service 精确匹配） |

**成功响应**（200, Content-Type: `application/xml;charset=UTF-8`）：
```xml
<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>admin</cas:user>
  </cas:authenticationSuccess>
</cas:serviceResponse>
```

**失败响应**：
```xml
<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationFailure code="INVALID_TICKET">
    ticket has expired
  </cas:authenticationFailure>
</cas:serviceResponse>
```

#### `GET /proxy`

| 参数 | 必填 | 说明 |
|------|------|------|
| `pgt` | 是 | Proxy Granting Ticket |
| `targetService` | 是 | 目标服务 URL |

**当前响应**：始终返回 `UNAUTHORIZED_SERVICE`（代理功能未实现）

#### `GET /proxyValidate`

与 `/serviceValidate` 行为一致（代理票据验证暂未实现差异化逻辑）。

### 15.2 CAS 客户端端点

#### `GET /cas/callback`

| 参数 | 必填 | 说明 |
|------|------|------|
| `ticket` | 是 | CAS 签发的 Service Ticket |
| `redirect` | 否 | 验证成功后重定向路径（默认 `/`） |

**行为**：后端验证 ST → 创建本地 session → 302 重定向

#### `POST /cas/slo`

| 请求头 | 值 |
|--------|-----|
| Content-Type | `text/xml` |

**请求体**：SAML LogoutRequest XML

**响应**：200 OK（session 已销毁）

### 15.3 错误码

| 错误码 | 触发条件 |
|--------|---------|
| `INVALID_REQUEST` | `/serviceValidate` 缺少 ticket 或 service 参数 |
| `INVALID_TICKET` | 票据不存在 / 格式错误 / 已消费 / 已过期 / 类型不匹配 |
| `INVALID_SERVICE` | service URL 与票据记录不匹配 |
| `UNAUTHORIZED_SERVICE` | 代理服务未授权或未实现 |

---

## 16. 配置参数

### 16.1 CAS 服务器配置

文件：`internal/server/config.go`

| 参数 | 类型 | 默认值 | 命令行参数 | 说明 |
|------|------|--------|-----------|------|
| Addr | string | `:8443` | `-addr` | 监听地址 |
| Domain | string | `cas.qiandu.com` | `-domain` | CAS 服务器域名 |
| DBPath | string | `./data/cas.db` | `-db` | SQLite 数据库路径 |
| TGTTTL | Duration | `2h` | — | TGT 有效期 |
| STTTL | Duration | `10s` | — | ST 有效期 |
| SecureCookie | bool | `false` | — | Cookie Secure 标志 |

### 16.2 CAS 客户端配置

文件：`internal/client/client.go`

| 参数 | 类型 | 默认值 | 命令行参数 | 说明 |
|------|------|--------|-----------|------|
| CASServerURL | string | `http://cas.qiandu.com:8443` | `-cas-url` | CAS 服务器地址 |
| ServiceURL | string | `http://www.qiandu.com:8081` | `-service-url` | 本服务基础 URL |
| SessionTTL | Duration | `30m` | — | 本地 session 有效期 |

### 16.3 常量

| 常量 | 值 | 文件 | 说明 |
|------|-----|------|------|
| `TGTCookieName` | `"TGC"` | `server/config.go` | TGC Cookie 名称 |
| `CSRFTokenLength` | `32` | `server/config.go` | CSRF token 字节数 |
| `UserKey` | `"cas_user"` | `client/middleware.go` | Context 用户名键 |
| `SessionCookieName` | `"CAS_SESSION"` | `client/middleware.go` | 客户端 session Cookie 名称 |
| `casNS` | `xmlns:cas="http://www.yale.edu/tp/cas"` | `xmlutil/response.go` | CAS XML 命名空间 |

### 16.4 超时与间隔

| 参数 | 值 | 文件 | 说明 |
|------|-----|------|------|
| CSRF Cookie MaxAge | `300` (5m) | `server/login.go` | CSRF token 有效期 |
| 清理间隔 | `60s` | `server/server.go` | 过期票据清理周期 |
| SLO HTTP 超时 | `5s` | `server/logout.go` | SLO 通知超时 |
| Session ID | `16 bytes` | `session/session.go` | Session ID 长度 |
| Ticket ID | `32 bytes` | `ticket/ticket.go` | 票据 ID 随机部分长度 |
| SQLite MaxOpenConns | `1` | `store/store.go` | SQLite 写入序列化 |

---

## 附录：项目文件清单

```
cas/
├── cmd/
│   ├── casserver/main.go          # CAS 服务器入口 + 种子数据
│   ├── webapp/main.go             # www.qiandu.com 入口
│   └── mailapp/main.go            # mail.qiandu.com 入口
├── internal/
│   ├── server/
│   │   ├── server.go              # Server 结构体 + 路由 + 清理协程
│   │   ├── config.go              # Config 结构体 + 默认值 + 常量
│   │   ├── login.go               # GET/POST /login + CSRF + ST 签发
│   │   ├── logout.go              # GET /logout + SLO 通知
│   │   ├── validate.go            # /validate + /serviceValidate + validateST
│   │   └── proxy.go               # /proxy + /proxyValidate（占位）
│   ├── client/
│   │   ├── client.go              # Client 结构体 + Config
│   │   ├── middleware.go          # RequireAuth 中间件 + GetUsername
│   │   ├── callback.go            # /cas/callback: ST 验证 + session 创建
│   │   └── slo.go                 # /cas/slo: SLO 接收 + session 销毁
│   ├── store/
│   │   ├── store.go               # SQLite 连接管理
│   │   ├── schema.go              # DDL 建表语句
│   │   ├── user.go                # User CRUD + bcrypt
│   │   ├── ticket.go              # Ticket CRUD + 消费 + 清理
│   │   └── service.go             # Service CRUD + 前缀匹配
│   ├── ticket/
│   │   └── ticket.go              # Type 枚举 + Generate + IsValidFormat
│   ├── session/
│   │   └── session.go             # 内存 Store + ST 反向索引
│   └── xmlutil/
│       ├── response.go            # CAS XML 生成/解析
│       └── slo.go                 # SAML LogoutRequest 构建/解析
├── templates/
│   ├── cas/                       # CAS 服务器 HTML 模板
│   │   ├── login.html             # 登录表单（含 CSRF + 成功状态）
│   │   ├── logout.html            # 登出确认
│   │   └── error.html             # 错误页面
│   ├── webapp/                    # www.qiandu.com HTML 模板
│   │   ├── index.html             # 公开首页
│   │   └── private.html           # 受保护页面
│   └── mailapp/                   # mail.qiandu.com HTML 模板
│       ├── index.html             # 公开首页
│       └── private.html           # 受保护页面
├── scripts/
│   └── setup.sh                   # 环境配置 + 构建脚本
├── go.mod                         # Go 模块定义
├── .gitignore                     # Git 忽略规则
├── LICENSE                        # MIT 许可证
└── README.md                      # 项目说明
```
