---
name: go-conventions
description: 本项目 Go 代码规约——idiomatic Go 优先于 Python parity；error 处理用显式 if err != nil + fmt.Errorf %w；HTTP: feat/gin 分支用 gin (学习用), main 用 stdlib；测试用表驱动 + httptest；新增 Go 概念/诊断 Go bug/做 idiomatic 决策时追加 learning.md；禁止建议 GOPROXY 国内镜像。写或编辑任何 *.go 文件、从 ./YuriAudio2Notion/ 移植逻辑、做框架/库选型时使用。
user-invocable: false
---

# Go 规约 — YuriAudio2Notion-go

本项目是**学习项目**: 用户用 Go 重写 Python 服务来学 Go。规则的总精神:
**直接给完整 Go 代码 (用户读完自行理解), 写惯用 Go (不机械翻译 Python)。**

CLAUDE.md 是权威详细文档; 本 SKILL.md 是高频规则速查 + 反模式黑名单。

---

## 1. Idiomatic Go > Python parity (内部结构)

**外部行为对齐 Python**:
- env 变量名 (`FANJIAO_SALT`, `NOTION_TOKEN` 等)
- Fanjiao 签名: `md5(query_params + FANJIAO_SALT)` → `signature` header
- Notion 字段名常量 (与 live database 对齐, 见 `internal/notionfields/`)

- webhook 路由名: `/webhook-album*` `/webhook-audio*` `/webhook-debug` (与 Python 一致)

**内部实现按 Go 写**:
| 不要 (Python 式) | 要 (Go 式) |
|---|---|
| 模拟单例 Config | struct + 构造函数注入 |
| `@property` getter | 大写导出字段, 直接读 |
| `asyncio.gather` | `golang.org/x/sync/errgroup` |
| `httpx.AsyncClient` 单例 | `*http.Client{Timeout: ...}` 显式超时 |
| 仿 `logging.getLogger` | `log/slog` (dev=text, prod=json) |
| Pydantic 校验层 | struct + json tags + handler 内手检 |
| `try/except` 异常流 | `if err != nil { return fmt.Errorf("场景: %w", err) }` |
| FastAPI | `feat/gin` 分支: gin (用户为学习主动选择); `main`: stdlib `net/http` |
| `notion-client` Python SDK | raw `net/http` (第三方 SDK pin 老 Notion-Version) |

## 2. 错误处理

- **一律** `if err != nil { return fmt.Errorf("当前在做什么: %w", err) }`
- error message 前缀写**当前函数在做什么** (e.g. `"fetch album"`), 而不是 `"failed to ..."`——读起来像调用栈, 不是"碰巧失败了"。
- `%w` 包装 (preserve `errors.Is/As`), 不用 `%v` 拼字符串。
- panic 仅留给"启动期 fail-fast"(`config.Load` 等), 业务路径绝不 panic。

## 3. HTTP

- 服务端: `http.Server{Addr, Handler, ReadTimeout, WriteTimeout, IdleTimeout}` 显式给三超时。
- 客户端: `&http.Client{Timeout: 60 * time.Second}` 显式上限。
- **三层 timeout 认知** (debug 时必须分清):

  | 层 | 字段 | 触发后 |
  |---|---|---|
  | Server | `http.Server.WriteTimeout` | 关 TCP 连接, **但 handler goroutine 继续跑** |
  | Client | `http.Client.Timeout` | 整次请求墙钟上限 |
  | ctx | `context.WithTimeout` | 通过 `http.NewRequestWithContext` 传给 client |

  详见 `learning.md` "Go 的 3 层 HTTP timeout" 章。

- 代理: 不在代码硬编码 proxy 地址; `http.DefaultTransport` 自动读 `HTTPS_PROXY`。

## 4. 测试

- 表驱动 + `t.Run(name, ...)` 子测试。范本: `internal/fanjiao/description_test.go`。
- **同包** (`package fanjiao`) 写测试, 直接调 unexported 函数; 不要无理由切到 `package xxx_test`。
- helper 函数加 `t.Helper()` 让失败行号指向调用方。
- 文件 IO 测试用 `t.TempDir()` (自动 cleanup)。
- mock HTTP 用 `httptest.NewServer`, 不引 `gomock` / `testify/mock`。
- slice/map 比较用 `reflect.DeepEqual`, 不用 `==`。

## 5. 并发

- `errgroup.Group` 跑并发拉取并自动收第一个 error。
- 共享状态结构体 + `sync.RWMutex` (读多写少时); 锁字段命名 `mu`, 第一个字段。
- helper 方法假设锁已持有时, 命名 `xxxLocked` (e.g. `flushLocked`) — 调用方一眼看出。

## 6. 维护 learning.md (重要)

**触发条件 — 出现任一即追加, 不要"以后再说"**:

- 解释了一个 Go 概念给用户
- 诊断了一个 Go 特有 / 容器 / 网络 bug
- 做了一个 Go-idiomatic 设计决策

**写作规则**:
- 短小: 规则 + 代码示例 + (有用时) Python/Java 对比
- 追加到对应章节; 章节列表见 `learning.md` 顶部目录
- 踩坑类用模板: 日期 / 场景 / 报错 / 原因 / 解决 / 学到的规则

## 7. Meta 文件可自由编辑

无需征求确认即可改: `CLAUDE.md`, `learning.md`, `README.md`, `.gitignore`, `.dockerignore`, `compose.yml`, `Dockerfile`, `.env.template`, `.claude/skills/*`。

`.env` 是用户本地配置, 不要修改。

## 不要建议 / 不要做

- ❌ **GOPROXY 国内镜像** (`goproxy.cn`, `GOSUMDB=sum.golang.google.cn`)——用户网络好, 噪音。
- ❌ **新框架/SDK** (chi, gin, echo, gorm, testify, gomock, viper, cobra) 除非用户问起。
- ❌ **Makefile / build 脚本**——`go build ./...` 够用。
- ❌ **抽前置过早**——"现在三处相似的代码"不必立刻抽函数; 等出现第四处再说。
- ❌ **加 features beyond scope**——bug fix 就修 bug, 别顺手"清理"。

## 写代码后检查清单

- [ ] error: 全部 `if err != nil { return fmt.Errorf("...: %w", err) }`
- [ ] 公共类型/函数: 短 doc comment (`// Foo 做 X`)
- [ ] 触及的逻辑: `_test.go` 加 case (表驱动)
- [ ] 出现了新 Go 概念: `learning.md` 追加 (不积累)
- [ ] `go build ./...` 通过
- [ ] `go vet ./...` 干净

## gin 分支 (`feat/gin`) 额外规则

- handler / 中间件里取 ctx **一律** `c.Request.Context()`, 不把 `c` 直接当 ctx 传下游.
- 改 ctx: `c.Request = c.Request.WithContext(ctx)` 再 `c.Next()`.
- 错误响应走 `abortWithError(c, status, msg)`; `Abort*` 之后紧跟 `return`.
- 解 body 用 `c.ShouldBindJSON` (不用 `c.BindJSON`——后者自动回纯文本 400, 响应形状不受控).
- 测试: `TestMain` 里 `gin.SetMode(gin.TestMode)`; 单测中间件用 `gin.New()` + `r.Use(mw)` 迷你引擎.
