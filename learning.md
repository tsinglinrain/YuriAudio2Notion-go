# Go 学习记录 — YuriAudio2Notion-go

本项目是把 Python 版的 [`YuriAudio2Notion`](./YuriAudio2Notion/) 重写为 Go 的练手项目。
本文件用于记录学习重点、踩过的坑、出现的报错与解决方式。**只追加，不覆盖**。

---

## 目录

- [环境与工具链](#环境与工具链)
- [模块与包 (modules & packages)](#模块与包-modules--packages)
- [基础语法与类型](#基础语法与类型)
- [类型系统与面向对象](#类型系统与面向对象)
- [错误处理 (errors & panics)](#错误处理-errors--panics)
- [并发 (goroutines & channels)](#并发-goroutines--channels)
- [HTTP 服务端](#http-服务端)
- [HTTP 客户端](#http-客户端)
- [JSON 与 struct tags](#json-与-struct-tags)
- [文件 IO 与持久化](#文件-io-与持久化)
- [配置与环境变量](#配置与环境变量)
- [部署与容器化 (Docker)](#部署与容器化-docker)
- [分层与职责](#分层与职责)
- [日志](#日志)
- [测试](#测试)
- [踩坑与报错](#踩坑与报错)

---

## 环境与工具链

> 记录 Go 版本、IDE 设置、`GOPROXY`、模块代理等。

- 安装版本：`go1.26.0 windows/amd64`
- 模块路径：`github.com/tsinglinrain/yuriaudio2notion-go`
- 初始化命令：`go mod init github.com/tsinglinrain/yuriaudio2notion-go`（2026-04-20）
- `GOPROXY`：`https://goproxy.cn,direct`（网络受限时设）
- 编辑器：VS Code + 官方 **Go** 扩展（发布者 Go Team at Google）

### 学到的点
- `go mod init <path>` 只生成 `go.mod`；`go.sum` 要等有依赖、跑完 `go mod tidy` 才会出现。
- 模块路径**通常**是仓库地址（`github.com/用户/仓库名`），即使现在还没有这个仓库——它只是一个 import 时的"全局唯一名字"。
- 后续别的包要用本项目的代码时，import 写 `github.com/tsinglinrain/yuriaudio2notion-go/<子目录>`。

### 格式化 / lint / 类型检查工具（2026-04-20）

Go 的哲学：**几乎全部官方自带**，不像 Python 要攒一套 (ruff + mypy + isort)。

| Python | Go |
|---|---|
| `ruff format` | **`gofmt`**（自带）或 **`goimports`**（顺带整理 import，推荐） |
| `mypy`（类型检查） | **不需要** —— `go build` 就是类型检查 |
| `ruff check` | **`go vet`**（自带基础） + **`staticcheck`**（第三方高级） |
| `pyright`（LSP） | **`gopls`**（Go 官方 LSP） |
| 聚合 linter | **`golangci-lint`**（大型项目才需要） |

**安装（Windows 11 + VS Code）**：
1. VS Code 装官方 **Go** 扩展（Go Team at Google 发布）
2. 打开 `.go` 文件，弹窗提示装工具 → **Install All**
3. 手动补装：
   ```bash
   go install golang.org/x/tools/gopls@latest
   go install golang.org/x/tools/cmd/goimports@latest
   go install honnef.co/go/tools/cmd/staticcheck@latest
   go install github.com/go-delve/delve/cmd/dlv@latest
   ```
4. 确认 `%USERPROFILE%\go\bin` 在系统 PATH（`go env GOPATH` 看路径）

**VS Code `settings.json` 关键配置**：
```json
{
  "[go]": {
    "editor.formatOnSave": true,
    "editor.codeActionsOnSave": { "source.organizeImports": "explicit" }
  },
  "go.formatTool": "goimports",
  "go.lintTool": "staticcheck",
  "go.lintOnSave": "package",
  "go.vetOnSave": "package"
}
```

**日常命令**：
```bash
gofmt -w .              # 格式化，修改文件
goimports -w .          # 格式化 + 增删 import
go vet ./...            # 基础静态检查
staticcheck ./...       # 高级静态检查
go build ./...          # 编译 = 类型 + 语法检查
```

**记住两条哲学差异**：
1. `gofmt` **零配置**——全世界 Go 代码一种风格，无争议
2. **没有 mypy**——Go 是静态类型，编译时就查

---

## 模块与包 (modules & packages)

- `go mod init <module-path>` 初始化模块；`module-path` 决定其他文件 `import` 时的写法。
- `go mod tidy` 在改完 `import` 后同步 `go.mod` / `go.sum`。
- 包名通常等于目录名；目录里所有 `.go` 文件必须 `package` 一致。
- 大写开头的标识符是 **导出的**（其他包可见），小写开头的只对本包可见。

> 与 Python 对照：Python 的"私有"是约定（`_foo`），Go 是语言强制的。

### 依赖管理：Go vs Python(uv) vs C++(vcpkg)

Go 的依赖管理是 **内置在 `go` 命令里**的，不像 Python 要装 `uv`、C++ 要配 `vcpkg`。
机制叫 **Go Modules**。

| 概念 | uv | vcpkg | Go |
|---|---|---|---|
| 项目清单 | `pyproject.toml` | `vcpkg.json` | **`go.mod`** |
| 锁文件 | `uv.lock` | `vcpkg.json + baseline` | **`go.sum`** |
| 安装/同步 | `uv sync` | `vcpkg install` | **`go mod tidy`** |
| 加包 | `uv add foo` | `vcpkg add port foo` | **`go get foo@latest`** |
| 升级 | `uv add foo --upgrade` | 改 baseline | **`go get -u foo`** |
| 全局缓存 | `~/.cache/uv` | `vcpkg/buildtrees` | `$GOPATH/pkg/mod` |
| 镜像源 | `--index-url` | registries | **`GOPROXY` 环境变量** |
| 虚拟环境 | `.venv/` | — | **不需要** |

常用命令：

```bash
go get github.com/x/y@v1.2.3   # 加依赖并锁版本
go mod tidy                    # 扫描 import 同步 go.mod / go.sum
go list -m all                 # 列依赖树（类似 uv tree）
go mod why github.com/x/y      # 解释为什么会依赖某个包
```

国内镜像（一次设置永久生效）：

```bash
go env -w GOPROXY=https://goproxy.cn,direct
go env -w GOSUMDB=sum.golang.google.cn
```

三条容易踩的"哲学差异"：

1. **没有虚拟环境**——每个项目靠 `go.mod` 隔离，依赖按版本号共享在全局缓存里，不会有"激活/未激活"问题。
2. **没有"安装到项目"这一步**——`go build` / `go run` 时自动从缓存取；目录里不会出现 `node_modules/` 或 `.venv/`。
3. **Semantic Import Versioning**：v2 及以上的库，import path 必须带 `/v2`（如 `github.com/foo/bar/v2`），否则版本不会按预期解析。新手最容易在这里栽。

---

## 基础语法与类型

> 记录在重写过程中第一次遇到的语法点。

### Go 类型系统全景（2026-04-20）

**A. 基本类型**
- 布尔：`bool`
- 整数：`int`（平台相关）、`int8/16/32/64`、`uint8/16/32/64`、`byte`(=uint8)、`rune`(=int32 Unicode 码点)
- 浮点：`float32`、`float64`（没有裸 `float`）
- 字符串：`string`（**不可变** UTF-8 字节序列）

**B. 复合类型**
- 数组 `[5]int` —— **定长**，长度是类型一部分，很少直接用
- 切片 `[]int` —— **变长**，对数组的视图，日常 99% 用这个
- 映射 `map[string]int` —— 哈希表
- 结构体 `struct{...}` —— 字段集合

> **slice ≈ Python list**，功能上几乎一模一样：变长、有序、可索引、能遍历、能 `append`。
> `map ≈ Python dict`。
> `struct ≈ Python dataclass/NamedTuple`（但字段类型编译期固定）。

### slice 常用操作（对照 Python list）

| 操作 | Python | Go |
|---|---|---|
| 长度 | `len(xs)` | `len(xs)` |
| 索引 | `xs[0]` | `xs[0]` |
| 切片 | `xs[1:3]` | `xs[1:3]` |
| 追加 | `xs.append(x)` | `xs = append(xs, x)` ← 必须接返回值 |
| 遍历 | `for x in xs:` | `for _, x := range xs {` |
| 带下标 | `for i, x in enumerate(xs):` | `for i, x := range xs {` |
| 空 | `[]` | `nil` 或 `[]int{}` |

`append` 是**函数不是方法**，且必须 `xs = append(xs, v)`——因为底层数组可能扩容返回新切片。

**C. 引用 / 间接类型**
- 指针 `*T`、函数 `func(...)...`、通道 `chan T`、接口 `interface{...}`

**D. 特殊**
- `error`（内建接口）、`any`（= `interface{}`）、`nil`（零值字面量）

**关键规则**：
- 无隐式类型转换。`int32` 和 `int64` 不能互传，必须 `int64(x)`。
- `int` 在 64 位机器上就是 int64；不明确要定宽就写 `int`。
- 所有类型都能用 `type MyName <底层类型>` 创建新类型；`type MyName = <底层类型>` 是别名（极少用）。

### 匿名 struct / 匿名 struct 切片

一次性的局部数据集合可以不命名：

```go
required := []struct {
    name string
    dst  *string
}{
    {"FANJIAO_SALT", &cfg.FanjiaoSalt},
    ...
}
```

- `[]struct{...}` 读作"匿名 struct 的切片"。
- 什么时候用：类型**只在一个函数里用一次**、不值得起名。
- 什么时候起名：跨函数/跨包、或者语义上有重复概念——就 `type Foo struct {...}`。

**为什么这里用切片而不是 `map[string]*string`**：切片**保序**，map 遍历顺序随机。要给用户报"缺失了哪些 env"时，保序能让错误信息稳定可复现。

---

### `*` 的两种用法 & 什么时候返回指针（2026-04-20）

`*` 容易混淆，因为它在**类型位置**和**值位置**意思不同：

| 写法 | 位置 | 含义 |
|---|---|---|
| `*T` | 类型 | "指向 T 的指针"类型 |
| `*p` | 值（前置运算符） | 解引用：读 `p` 指向的值 |
| `&v` | 值（前置运算符） | 取地址：`v` → `*T` |

**关键**：`*p` 只能对指针用。对 slice 用 `*xs` 是编译错。

### 不同类型的"传递开销"——决定要不要加 `*`

Go 不是所有类型都"平等"的。有些类型**本身就自带引用**，拷贝时只拷几个字段的 header，无需再包 `*`：

| 类型 | 本质 | 拷贝开销 | 返回时要 `*` 吗 |
|---|---|---|---|
| struct（大） | 所有字段连续存 | 全量拷贝（几百字节） | **要** `*T` |
| slice `[]T` | 内部 3 字段（ptr + len + cap） | 24 字节 | **不要** |
| map `map[K]V` | 内部指向哈希表的指针 | 8 字节 | **不要** |
| chan `chan T` | 内部 channel 指针 | 8 字节 | **不要** |
| func `func(...)` | 函数指针 | 8 字节 | **不要** |
| string | ptr + len（16 字节） | 16 字节 | **不要** |
| int/bool/float64 | 原始值 | 8 字节或更少 | **不要** |

所以：
```go
func (c *Client) FetchAlbum(...) (*Album, error)  // Album 大 → *Album
func (c *Client) FetchCV(...)    ([]CV, error)    // slice 自带引用 → 直接 []CV
```

**`return &env.Data` vs `return env.Data.CVs`**：前者取 struct 地址，后者切片值本来就轻量，直接返回即可。

### 反例：`*[]T` 几乎不用

唯一用处：让函数**重新赋值整个切片**并影响调用方。但这种需求 idiomatic Go 永远用"返回新切片"代替：

```go
xs = resize(xs, 10)   // 而不是 resize(&xs, 10)
```

切片扩容也是这个原因：`xs = append(xs, v)` 必须接返回值——扩容后 header 指向新底层数组，旧 `xs` 失效。

---

### 填充式 API —— 指针参数作"输出"（2026-04-20）

Go 所有参数都是**值传递**（struct 会整体拷贝）。想让函数改调用者的变量：**传指针**。

```go
var env envelope[Album]
c.fetch(ctx, url, query, &env)   // &env 传地址，fetch 内部能写回 env
```

`fetch` 函数签名是 `(out any) error`：返回 `error`，产出通过指针参数写回。Go stdlib 到处是这种模式：
- `json.Unmarshal(data, &v)`
- `json.Decoder.Decode(&v)`
- `sql.Rows.Scan(&a, &b)`
- `xml.Unmarshal`、`gob.Decoder.Decode`

**硬规则**：这类 `any` 参数**必须传指针**，传值会返回 `non-pointer` 错误。

**Python 对照**：Python 的 dict/list 天然引用传递，"output param" 无感；Go 必须显式 `&`。

---

### 指针与 `&` 取地址（2026-04-20）

`&Config{...}` = **先用 struct 字面量造一个 Config 值，再用 `&` 取它的地址**，结果是 `*Config`。

三种等价写法，**写法 1 是最常用的**：

```go
cfg := &Config{Env: "dev"}         // 1. &struct字面量 ← 最常用
var tmp = Config{Env: "dev"}
cfg := &tmp                         // 2. 先声明值，再取地址
cfg := new(Config)                  // 3. new 返回 *Config（零值），字段另外赋
cfg.Env = "dev"
```

**什么时候返回/传指针**：
- 需要表达"没有对象"（用 `nil`）
- struct 较大，避免拷贝
- 构造函数 `New() / Load() / Open()` 惯例返回 `*T`
- 需要修改对象

**Go 指针的三条安全特性**（比 C 安全，比 Python 可控）：
1. 没有指针算术（不能 `p++`）
2. GC 管生命周期，不用 `free`
3. 编译器**逃逸分析**决定对象放堆还是栈：`&Config{}` 没逃出函数 → 可能直接栈分配；被返回或存到全局 → 放堆。自动完成，无感。

Python 对照：Python 所有对象都是引用，相当于 Go "永远传指针"；Go 让你自己选。

---

### 第一次写 `main.go` 学到的（2026-04-20）

- **`package main` 是入口包**，名字固定；其他包名通常等于所在目录名。
- **`func main()` 是入口函数**，没有参数、没有返回值。一个程序里只能有一个。
- **类型写在变量后面**：`func f(w http.ResponseWriter, r *http.Request)`，和 C/Python/TS 的"类型在前/冒号后"反着。
- **`*` 是指针**：`*http.Request` = 指向 `http.Request` 的指针。Go 的指针没有 C 的指针算术，安全得多。
- **`:=` 短变量声明**（仅首次出现时用，自动推断类型）；后续赋值用 `=`。
  ```go
  addr := ":5050"   // 等价于 var addr string = ":5050"
  addr = ":6060"    // 重新赋值用 =
  ```
  **三种等价写法**：
  ```go
  var startTime time.Time = time.Now()  // 完整：var + 类型 + 初值
  var startTime = time.Now()            // 省类型：编译器从右边推断
  startTime := time.Now()               // 短声明：连 var 都省 ← 最常用
  ```
  **`:=` 的 4 条规则**：
  1. 只能在**函数内部**用；包级别变量必须写 `var`。
  2. 第一次出现时用；同一个变量第二次赋值用 `=`，否则报 `no new variables on left side of :=`。
  3. 类型一旦定下来不能换（静态类型）。
  4. 多返回值时只要左边**至少有一个新变量**就合法——这是 `:=` 最常见的用法：
     ```go
     v, err := doA()
     w, err := doB()   // w 新、err 复用，OK
     ```
  > Go 仍然是**强静态类型**，类型只是被推断了，不是没有。约等于 C++ 的 `auto x = ...`。
- **`if` 可带初始化语句**，是 Go 最常见的写法之一；`err` 的作用域被限制在 `if` 块内：
  ```go
  if err := http.ListenAndServe(addr, nil); err != nil {
      log.Fatal(err)
  }
  ```
- **`import` 用括号一组写**；标准库直接写名字（如 `"net/http"`），第三方写完整 import path。
- **没用到的 import 或变量编译会报错**——Go 强制要求干净，不像 Python 会容忍。

### 函数是一等公民 / 匿名函数

- Go 的函数可以**当值传递**、当返回值、赋给变量。和 Python 一样。
- **匿名函数**：去掉函数名直接写：
  ```go
  mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
      fmt.Fprintln(w, "hi")
  })
  ```
  比 Python `lambda` 强——可以多行、任意语句、不限于一个表达式。
- 匿名函数还能**捕获外层变量**（闭包），见上面 `/health` handler 捕获 `startTime` 的例子。

### handler 参数 `w` 和 `r`

- `w` 和 `r` 是**形参名**，叫什么都行；但 Go 圈约定就这两个名字，换了能跑但不像 Go 代码。
- `w http.ResponseWriter`：接口类型，**不带 `*`**——接口本身就是引用语义。代表"任何能往响应里写东西的对象"。
- `r *http.Request`：struct 指针，**带 `*`**——避免每次请求拷贝一大坨字段。
- handler 签名是 `net/http` 写死的：`func(http.ResponseWriter, *http.Request)`，类型/顺序不能动，否则 `mux.HandleFunc` 编译不过。

---

## 类型系统与面向对象

> Go **没有类、没有继承**——这是它最激进的设计选择之一。来自 Python / C++ 的人最容易在这里卡住。（2026-04-22）

### Go 的"类" = struct + method

数据和行为**分开声明**，用 receiver 绑定：

```go
// 数据
type Client struct {
    httpClient *http.Client
    salt       string
}

// 行为——(c *Client) 就是 receiver，相当于 Python 的 self
func (c *Client) FetchAlbum(ctx context.Context, id string) (*Album, error) {
    // c.httpClient / c.salt 就能访问
}
```

| Python | Go |
|---|---|
| `class Client:` | `type Client struct { ... }` |
| `def method(self, x):` | `func (c *Client) Method(x T)` |
| `self.field` | `c.field` |
| `__init__` | 工厂函数 `func New(...) *Client` |
| `_private_method` | 方法/字段首字母小写 |
| `public_method` | 方法/字段首字母大写 |

**Receiver 命名**：短名字（1–2 字母），通常是类型首字母——`(c *Client)`、`(a *Album)`、`(d *Description)`。**不要写 `self` / `this`**。

### 指针 receiver vs 值 receiver

```go
func (c *Client) X()  // 指针 receiver：可修改 c 的字段；大 struct 不拷贝
func (c Client) X()   // 值 receiver：拿到拷贝；小类型（time.Time）才用
```

**规则**：
- 方法要修改 struct 字段 → 必须指针 receiver。
- struct 字段多 / 大 → 指针 receiver（避免拷贝）。
- **同一个类型的所有方法 receiver 风格要统一**，别一半指针一半值。
- 绝大多数业务类型（`Client`、`Server`、`Album`）都用指针 receiver。

### 没有继承，只有组合（embedding）

Python 的 `class SubClient(BaseClient)` 在 Go 里**写不出来**。两种替代：

**1. Embedding（匿名字段嵌入）——语法像继承，语义是"has-a"**：

```go
type Base struct { httpClient *http.Client }
func (b *Base) fetch(...) { ... }

type AlbumClient struct {
    Base              // 匿名嵌入（字段名就叫 Base）
    albumURL string
}

var a AlbumClient
a.fetch(...)          // 编译器自动转发到 a.Base.fetch(...)
```

**不是继承**：没有虚函数、没有多态、没有 `super.xxx()`。只是 Go 帮你把 `a.Base.fetch()` 的 `.Base` 省掉了。

**2. 扁平化（更 Go，推荐）**：

既然只是数据不同（三个 baseURL），就合成**一个** struct + 字段区分：

```go
type Client struct {
    httpClient *http.Client
    albumURL, cvURL, audioURL string
    salt       string
}
func (c *Client) FetchAlbum(...) { ... }
func (c *Client) FetchCV(...)    { ... }
func (c *Client) FetchAudios(...){ ... }
```

Python 版三个子类（Album / CV / Audio Client）到 Go 就合成一个 `Client`——**这不是偷懒没抽象，这就是 Go 惯例**。

### 多态靠 interface，不靠继承

Go 的 interface **隐式满足**：方法签名对上就算实现，不需要 `implements` / `extends`。

```go
type Fetcher interface {
    Fetch(ctx context.Context, id string) ([]byte, error)
}

// Client 没声明"我实现 Fetcher"——只要有匹配方法就行
var f Fetcher = &Client{...}
```

这叫 **structural typing** / 鸭子类型。测试要 mock 某个依赖？定义一个 interface，业务代码依赖 interface，测试里塞 fake 实现即可——比继承解耦得多。

### "不是所有函数都要挂成方法"

这是 Python 思维最容易入脑的一点。Python 里所有逻辑都挂在 `class` 下，因为"class 是命名空间"。Go 里**包 (package) 才是命名空间**，所以：

- 一个函数只是读参数、返回结果、**不读写 struct 状态** → 写成**普通函数**，不要挂方法。
- 多个函数围绕同一份状态操作（如 `Client` 的 httpClient / salt） → 挂成方法。

例：parser 类的所有 `_extract_xxx(self)` 在 Python 里必须挂方法（因为要读 `self.additional_info`）。Go 里直接 `extractXxx(additional string) int`——纯函数，更简单。最终的结果容器 `Description struct` 不需要是"有方法的类"，只是数据聚合。

### 构造函数模式：`New` / `NewXxx`

Go **没有 `__init__` / `constructor` 关键字**。约定写一个返回 `*Xxx` 的普通函数：

```go
// Python: __init__      Go: 普通函数
func NewService(client *Client) *Service {
    return &Service{client: client}
}

svc := NewService(client)
```

命名惯例：

| 包里有几个主类型 | 函数名 |
|---|---|
| 只有一个（典型 `Client` 类） | `New` —— `fanjiao.New(cfg)` |
| 多个 | `NewXxx` —— `fanjiao.NewService(client)` |

**为什么要这么一个函数，不直接字面量构造 `&Service{client: c}`？**

1. **字段私有就被迫用构造函数**：`Service.client` 是小写 = 包外不可见，包外只能通过 `NewService` 创建。这是 Go 做**封装**的主要手法——不依赖 `private` 关键字，靠"首字母大小写 + 包边界"。
2. **校验 / 默认值 / 初始化副作用**都集中在一处：
   ```go
   func NewService(client *Client) *Service {
       if client == nil { panic("nil client") }  // 校验
       return &Service{
           client: client,
           cache:  make(map[string]*Album),        // 零值 map 不能写，必须 make
       }
   }
   ```
3. **把依赖写在签名上**：`NewService(client *Client) *Service` 一眼就知道"Service 需要 Client"——这就是**依赖注入 (DI)**。测试时可以塞 fake，生产时塞真货。避免 Service 自己 new Client 这种"藏依赖"写法。

### "Zero value is useful"——不需要构造函数的反例

Go 标准库特别强调"**零值可用**"：某些类型 `var x T` 得到的零值状态就能直接用，不需要构造函数。

```go
var buf bytes.Buffer    // 零值即可用，直接 WriteString
buf.WriteString("hi")

var m sync.Mutex        // 零值即可用，直接 Lock
m.Lock()

var wg sync.WaitGroup   // 零值即可用
wg.Add(1)
```

写自己的类型时值得问一下："零值能用吗？"能用就**省掉** `NewXxx`，调用方 `var x Xxx` 就开干——更少的 API，更少的出错路径。

但**带指针字段 / map / chan 的类型零值通常不可用**（`client==nil` 调方法会 panic、`nil map` 不能写、`nil chan` 会死锁）——这些必须有构造函数。`Service`、`Client` 都属于这类。

### 常量、typed string 与枚举模拟

Go **没有 `enum` 关键字**。模拟 Python `StrEnum` 的惯用做法：**定一个 string 的命名类型 + `const` 块一次定义多个常量**。在 `internal/notionfields/` 里写的就是这个套路：

```go
type AlbumField string                              // ① 命名类型——底层 string，类型系统里是独立类型

const (                                             // ② const 分组语法——一次声明多个
    AlbumName         AlbumField = "Name"
    AlbumPlay         AlbumField = "播放"
    AlbumTags         AlbumField = "Tags"
    AlbumMainCV       AlbumField = "cv主役"
    // ...
)
```

**为什么要用 typed string 而不是直接 string？**

类型安全。写成 `type AlbumField string` 后，函数签名 `func setField(f AlbumField, val any)` 只接受 `AlbumField`：

```go
setField(AlbumName, "foo")    // ✓
setField("Name", "foo")        // ✗ 编译错误：string 不是 AlbumField
```

拒绝魔法字符串——重构改字段名时编译器会逐点提醒。

**`const` vs `var`**：
- `const` —— **编译期常量**，只能赋**字面量**或字面量表达式（`"Name"`、`1+2`、另一个 const）。不可变，零开销。
- `var` —— 运行时变量，可以是任何表达式（`regexp.MustCompile(...)`、函数调用）。
- 字段名都是字符串字面量 → **用 `const`**。

### Go 命名惯例（和 Python 差别最大的几条）

1. **PascalCase 导出 / camelCase 私有**。没有 `_` 前缀约定，没有 `public` / `private` 关键字——**首字母大小写就是访问控制**。`AlbumName` 可导出，`albumName` 包内可见。
2. **缩略词 (initialism) 全大写**。这是 [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments#initialisms) 的铁律：

   | ✓ | ✗ |
   |---|---|
   | `URL` | `Url` |
   | `ID` | `Id` |
   | `API` | `Api` |
   | `HTTP` | `Http` |
   | `JSON` | `Json` |
   | `CV` | `Cv` |

   例：`AudioURL`、`FanjiaoAlbumID`、`parseJSON`。`gofmt` 不报，但 `staticcheck` / `go vet -all` 会提示。

3. **没有类作命名空间，所以同组常量靠前缀区分**。Python 里 `AlbumField.NAME` 和 `AudioField.NAME` 可共存，因为类名就是命名空间。Go 的命名空间粒度是**包**，同包内不能两个都叫 `Name` → 必须 `AlbumName` / `AudioName`。

   **保持前缀一致**：如果决定了用 `Album` 前缀，就所有 AlbumField 常量都要带，不要一半带一半不带。

### 同包分文件

Go 的命名空间是**包**而不是文件。一个包里可以有任意多 `.go` 文件，**它们共享同一个命名空间**。所以当常量（或类型）变多时，按主题拆文件：

```
internal/notionfields/
├── album.go     // AlbumField + 所有 Album 字段 const
└── audio.go     // AudioField + 所有 Audio 字段 const
```

调用方还是 `import "github.com/.../internal/notionfields"`，用 `notionfields.AlbumName` / `notionfields.AudioName`——**文件拆分对调用方完全透明**。这是 Go 组织代码的基础手法。

### 复合字面量：什么时候能省内层类型？

嵌套 map / slice / struct 字面量，Go 允许省略**内层**的类型——**前提**是外层的 element 类型是具体复合类型（map、slice、struct、array）。

```go
// ✓ 能省：外层元素类型 = map[string]any（具体复合类型）
var xs = []map[string]any{
    {"a": 1},        // 编译器知道这里是 map[string]any
    {"b": 2},
}

// ✗ 不能省：外层元素类型 = any（非具体复合类型）
var m = map[string]any{
    "title": {"a": 1},    // ERROR: cannot use {...} as any value
}
```

**`any`（= `interface{}`）不是复合类型**，编译器无从推断 `{...}` 应该是 map、slice 还是 struct。必须写全：

```go
var m = map[string]any{
    "title": map[string]any{"a": 1},   // ✓
}
```

### `gin.H` 套路：用别名缩短嵌套字面量

上面这条规则的副作用是：构造多层 `map[string]any` 的 JSON-like 字面量时非常啰嗦。Go 社区（Gin 框架、各种 Web 库）流行的解法：**定义一个 1 字母别名**，让嵌套读起来接近 JSON。

```go
type H = map[string]any     // 注意：= 是关键，这是 alias

func Title(text string) H {
    return H{
        "title": []H{
            {"text": H{"content": text}},   // 最内层的 H 不能省（外层值类型是 any）
        },
    }
}
```

比写成 `map[string]any` 短得多，但**保留了外层 H 这一层必需的类型标注**。

### `type H = T` (alias) vs `type H T` (new type)——**一个等号差距巨大**

这两个语法极像，语义天差地别。写错会让封装类型接口失效。

```go
type H = map[string]any    // ① alias：H 和 map[string]any 是同一个类型，可互换
type H  map[string]any     // ② new type：H 是新类型，底层是 map[string]any
```

| | alias（带 `=`） | new type（不带 `=`） |
|---|---|---|
| 本质 | **同一个类型的第二个名字** | 全新类型，与底层是独立类型 |
| 互换 | `var h H; var m map[string]any = h`  ✓ | 必须显式 `map[string]any(h)` 转换 |
| 能加方法 | ✗ 不能（它就是 `map[string]any`，不能给内置类型加方法） | ✓ 可以 |
| 典型用途 | **只是换个短名字**、给长类型起别名 | 造一个行为独立的新类型（如 `type Properties map[string]any`） |

**经验法则**：
- 想给类型**加方法**、想**语义上区分开**（"这不是普通 map，是 Properties！"） → **new type**（不带 `=`）
- 想**缩短嵌套字面量**、想让两个名字指同一个东西 → **alias**（带 `=`）

项目里的实际用法：

```go
type Properties map[string]any   // new type——对外的主 API 类型，有"页面属性"语义
type H = map[string]any          // alias——包内构造嵌套 JSON body 的速记
```

同一个底层结构，两种不同角色。

**加分细节**：alias 在标准库也有——`type byte = uint8`、`type rune = int32` 都是 alias。这保证 `byte` 和 `uint8` 在任何场合完全等价。反之 `type error interface{...}` 是完整定义、不是别名。

### 函数类型（first-class function）与给它起名

Go 里 **`func(X) Y` 本身就是一个类型字面量**——和 `int`、`string`、`[]byte`、`map[string]any` 同级。可以直接用，也可以 `type` 起名。

```go
// 直接使用（不起名）
var fn func(int) bool = isEven
if fn(42) { ... }

// 起名
type Predicate func(int) bool
type Middleware func(http.Handler) http.Handler
type Reducer func(int, int) int
```

#### 如何读这些签名

```
type Middleware func(http.Handler) http.Handler
     ─────────  ─────────────────  ─────────────
     ①类型名     ②参数类型（1 个）    ③返回值类型（1 个）
```

三部分拆开看：

1. `type Middleware` —— 新类型名
2. 括号里是**参数列表**。多参数用逗号分隔：`func(a, b int) bool`。
3. 括号外是**返回值类型**。多返回值用括号括起来：`func(string) (int, error)`。

`func(http.Handler) http.Handler` 里**没有逗号**——所以它是"1 个参数 + 1 个返回值"，不是"两个参数"。

#### 重要：命名函数类型不等于"特殊的返回值类型"

```go
type Middleware func(http.Handler) http.Handler
```

容易读成"Middleware 是特殊的 http.Handler"——**错**。`Middleware` 和 `http.Handler` 是**两个完全独立的类型**：

| 类型 | 角色 |
|---|---|
| `http.Handler` | **执行者**：处理 HTTP 请求 |
| `Middleware` | **改造器**：吃一个执行者，包一层外壳后吐出新的执行者 |

`Middleware` 只是"一种装着特定 shape 函数的盒子"——类比 `type Celsius float64`，`Celsius` 是盒子，不是"特殊的 float64"。

#### 为什么要命名

1. **语义化**：`Middleware` > `func(http.Handler) http.Handler`。
2. **少打字、防打错**：签名出现 N 次时少打 N-1 次。
3. **能挂方法**——只有**命名类型**才能挂方法，函数类型字面量不行：
   ```go
   // 标准库的经典招数：
   type HandlerFunc func(ResponseWriter, *Request)

   // 挂 ServeHTTP 方法，让普通函数自动满足 Handler 接口
   func (f HandlerFunc) ServeHTTP(w ResponseWriter, r *Request) {
       f(w, r)
   }
   ```
   这就是你为什么写 `http.HandlerFunc(func(w, r){ ... })` ——把匿名函数**转换**成命名的函数类型，获得 `ServeHTTP` 方法，自动实现 `Handler` 接口。

#### Python / C++ 对照

**概念都存在，Go 语法更轻**：

| 语言 | 给函数签名起名 |
|---|---|
| Python | `Middleware: TypeAlias = Callable[[Handler], Handler]`（要 import `typing`） |
| C++ | `using Middleware = std::function<Handler(Handler)>;`（要 include `<functional>`，运行时有开销） |
| C（老式） | `typedef Handler (*Middleware)(Handler);`（函数指针） |
| Go | `type Middleware func(Handler) Handler`（原生、零开销） |

**和 Python 装饰器对照**：你用过的 `@decorator` 本质是同一件事：

```python
def my_decorator(fn):           # 吃一个函数
    def wrapper(*args):         # 返回一个函数
        ...
    return wrapper
# my_decorator 的类型就是 Callable[[Callable], Callable]
# —— 和 Go 的 Middleware 形状相同
```

Go 没 `@` 语法糖，但这个能力等价——手动一层层套就是。

#### 对应本项目

```go
// internal/api/middleware.go
type Middleware func(http.Handler) http.Handler

func VerifyAPIKey(expectedKey string) Middleware { ... }
func LogRequests() Middleware { ... }

// 用法：把多个 middleware 组合起来
mux.Handle("POST /x", chain(LogRequests(), VerifyAPIKey(key))(myHandler))
```

`chain(...)` 本身也是个接受 Middleware、返回 Middleware 的函数——**Middleware 既是参数类型也是返回值类型**。这在函数式编程里叫 "higher-order function"（高阶函数）。

---

## 错误处理 (errors & panics)

- Go 没有异常；函数通过 **多返回值** 返回 `(value, error)`。
- 习惯写法：
  ```go
  v, err := doSomething()
  if err != nil {
      return fmt.Errorf("doSomething: %w", err)
  }
  ```
- `%w` 包装错误，调用方可用 `errors.Is` / `errors.As` 解包。
- `panic` 只用于"不可能发生"的情况；正常错误一律用 `error`。

> 与 Python 对照：Python 的 `try/except` → Go 的"if err != nil"。

### 多返回值与 `(T, error)` 惯例（2026-04-20）

函数签名里 `func Load() (*Config, error)` 的 `(*Config, error)` 就是返回值类型列表。

- **Go 原生支持多返回值**，不是像 Python 那样打包成 tuple。
  ```go
  cfg, err := config.Load()   // 两个独立变量，不是拆包一个 tuple
  ```
- **返回值个数的括号规则**：
  | 个数 | 写法 |
  |---|---|
  | 0 | 省略 |
  | 1，未命名 | `func f() int` |
  | 1，命名 | `func f() (n int)` ← 括号必需 |
  | ≥2 | `func f() (int, error)` ← 括号必需 |

- **铁律**：`error` 永远是**最后**一个返回值；err 非 nil 时其他返回值当作无效。
- **为什么返回 `*Config` 而不是 `Config`**：
  1. 出错时 `return nil, err` 能明确表示"无对象"——值类型返回不了 nil
  2. 避免大 struct 拷贝（指针永远 8 字节）
  3. Go 惯例：`New() / Load() / Open()` 这类构造函数几乎都返回 `(*T, error)`

### `error` 是内建接口

```go
type error interface {
    Error() string
}
```

任何实现了 `Error() string` 的类型都能当 error。`nil` 是"无错误"值。
`fmt.Errorf("boom: %w", cause)` 是最常用的构造方式，`%w` 支持错误包装。

---

## 并发 (goroutines & channels)

> 在做 FanjiaoService 并发拉取和 server 优雅退出时总结（2026-04-22）。

### 并发 ≠ 多线程 ≠ 多进程

| 概念 | 本质 | Go 里的体现 |
|---|---|---|
| **并发 (concurrency)** | 结构上多个任务"交错执行"，不要求同时 | goroutine |
| **并行 (parallelism)** | 物理上多个任务"同时运行"，要求多核 | goroutine 自动在多核上并行 |
| **多线程** | OS 线程（栈 ~1MB） | Go runtime 内部用 `GOMAXPROCS` 个 OS 线程，对用户透明 |
| **多进程** | 独立进程、独立内存、靠 IPC 通信 | Go 几乎不用 |

**Goroutine 不是 OS 线程**——初始栈 ~2KB，百万级 goroutine 无压力。Go runtime 把几百万 goroutine 多路复用到几个 OS 线程。**没有 Python 的 GIL**，CPU / IO 密集都真并行。

Python → Go 心态调整：
- 别纠结"多线程 vs 多进程"——Go 直接 `go f()`。
- 别写 `async/await`——同步调用在 goroutine 里自然就是非阻塞的（stdlib HTTP / 文件 IO 底层已 hook runtime）。

### Goroutine

```go
go f()              // 异步启动；main 退出时所有 goroutine 被杀
go func() { ... }() // 匿名函数 + () 立即调用
```

注意：**goroutine 可能还没跑 main 就退出了**——所以长期运行的服务要在主 goroutine 里阻塞等待（例如 select）。

### Channel 基础

Channel 是 goroutine 之间的**类型安全通信管道**。

```go
ch := make(chan int)        // 无缓冲：发送方阻塞到接收方到位——"握手"
ch := make(chan int, 1)     // 缓冲=1：可预存一个；满了再发则阻塞
ch := make(chan int, 100)   // 缓冲=100

// 操作符 <-（箭头指向数据要去的地方）
ch <- 42          // 发送：42 进 ch
v := <-ch         // 接收：从 ch 拿一个赋给 v
<-ch              // 接收并丢弃——只关心"事件发生了"

close(ch)         // 关闭 channel
v, ok := <-ch     // ok=false 表示 channel 已关闭且空
```

### Channel 方向类型（只收 / 只发 / 双向）

```go
var ch chan int       // 可收可发
var ch chan<- int     // 只发（发送端看到的类型，箭头=发送方向）
var ch <-chan int     // 只收（接收端看到的类型，箭头=接收方向）
```

函数签名里**限定方向**比双向更安全：

```go
func producer(out chan<- int) { ... }  // 函数里只能 out <- v，不能读
func consumer(in <-chan int)  { ... }  // 函数里只能 <-in，不能写
```

### 缓冲 vs 无缓冲

- **无缓冲**：发送和接收必须**同步配对**。适合做"信号同步"——等一个事件发生。
- **缓冲=N**：发送方在缓冲满之前**不阻塞**。适合"事件队列""解耦生产消费速度"。

```go
done := make(chan struct{})         // 无缓冲，仅用来传"完成"信号
go func() { ... ; close(done) }()
<-done                              // 主 goroutine 阻塞等"完成"

errCh := make(chan error, 1)        // 缓冲=1：生产方塞完就走，不等消费
```

项目里的 `serverErr := make(chan error, 1)` 和 `stop := make(chan os.Signal, 1)` 都用 1 的原因——**发送方不能被阻塞**（server goroutine 报错要立刻退；signal 回调不能等）。

### `select` —— 多路复用 channel 的 switch

`switch` 比较表达式值；`select` 的每个 case **必须是 channel 操作**（收或发）。**阻塞到某个 case 能进行**——多个 ready 时随机挑一条（防饥饿）。

```go
select {
case err := <-serverErr:
    log.Fatalf("server error: %v", err)
case sig := <-stop:
    slog.Info("shutdown", "signal", sig)
case <-time.After(5 * time.Second):
    // 超时兜底
case <-ctx.Done():
    // 上游取消
default:
    // 非阻塞 select：没有 case ready 时直接跑 default
}
```

**mental model**：同时守着几个水龙头，哪个先出水就接哪个。

**易错点**：`select {}`（空大括号）会**永远阻塞**——偶尔作"挂起主 goroutine"技巧用，但别写错。

### `signal.Notify` —— 把 OS 信号转成 channel 消息

把"信号回调"这件异步事情，变成"channel 收消息"这件同步语义——统一接入 `select`。

```go
stop := make(chan os.Signal, 1)
signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
<-stop                            // 阻塞等 Ctrl+C / SIGTERM
```

**必须缓冲=1**：信号来得快，channel 没人读就丢——缓冲给回调一个"塞进去就走"的空间。

### 优雅退出模式（graceful shutdown）

`cmd/server/main.go` 用到的完整套路：

```go
serverErr := make(chan error, 1)
stop := make(chan os.Signal, 1)
signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

// server 在独立 goroutine 跑
go func() {
    if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
        serverErr <- err
    }
}()

// 主 goroutine 等两件事之一
select {
case err := <-serverErr:      // 路径 A：server 意外挂了
    log.Fatalf(...)
case sig := <-stop:           // 路径 B：收到退出信号
    slog.Info("shutdown", "signal", sig)
}

// 让正在处理的请求跑完再关 listener
shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
srv.Shutdown(shutdownCtx)
```

为什么要这么做？**Docker / K8s 杀容器时发 SIGTERM，直接 os.Exit 会斩断正在跑的 PATCH 请求，产生半成品数据**。`Shutdown()` 停止接新连接 + 等现有连接自然结束，数据一致性保住。

### `errgroup` —— 并发多 goroutine + 一起收错

`golang.org/x/sync/errgroup` 是 `sync.WaitGroup` 的增强版：任一 goroutine 返回 error，整组 ctx 立即 cancel，其他正在跑的 HTTP 请求通过 ctx 自动打断。

```go
g, gctx := errgroup.WithContext(ctx)

g.Go(func() error {
    a, err := client.FetchAlbum(gctx, id)
    if err != nil { return err }
    album = a
    return nil
})

g.Go(func() error {
    c, err := client.FetchCV(gctx, id)
    if err != nil { return err }
    cvs = c
    return nil
})

if err := g.Wait(); err != nil {
    return nil, err
}
```

对照：`asyncio.gather(fetch_album(), fetch_cv())` ≈ `errgroup.Group.Wait()`。Go 不需要 `async/await` 关键字。

### HTTP server 的隐式并发

`http.Server` **每个请求自动在独立 goroutine 跑**。你写的 handler 只管当前一个请求，stdlib 帮你并发——所以你的 webhook handler **天然支持同时处理多个请求**，不用自己写 goroutine 管理。

**关键**：handler 里共享的东西（`*fanjiao.Client`、`*notion.Client`）必须**并发安全**——都是单例、方法内部只读/持有 `*http.Client`，天然安全。

### `sync.RWMutex`：读多写少的锁（2026-04-27）

`sync.Mutex` 是**互斥锁**——同一时刻只允许一个持有者，读写不分。`sync.RWMutex` 是**读写锁**——读和读不互斥，但写排他：

| API | 作用 |
|---|---|
| `Lock()` / `Unlock()` | 写锁：独占，连读也阻塞 |
| `RLock()` / `RUnlock()` | 读锁：可以多个 goroutine **同时持有** |

```go
type CoverCache struct {
    mu      sync.RWMutex
    entries map[string]string
}

func (c *CoverCache) Get(k string) (string, bool) {
    c.mu.RLock()              // ← 多个 Get 可以并发
    defer c.mu.RUnlock()
    v, ok := c.entries[k]
    return v, ok
}

func (c *CoverCache) Set(k, v string) {
    c.mu.Lock()               // ← 此时所有读、写都阻塞
    defer c.mu.Unlock()
    c.entries[k] = v
}
```

**什么时候选哪个**：

- **`Mutex`**：默认。读写比例平均、临界区很短、想要最简单的正确性 → 一律用 `Mutex`。
- **`RWMutex`**：明确知道**读远多于写**（典型的缓存、配置）→ 用读锁能让 N 个 goroutine 真正并发读，吞吐量提升。

**陷阱**：

1. **不能"升级"**——拿了 `RLock()` 后再 `Lock()` 会死锁。
2. **不能递归**——同 goroutine 二次 `Lock()` 也死锁。
3. **`RWMutex` 比 `Mutex` 略贵**——读锁要维护读者计数。**临界区极短时 `Mutex` 反而更快**。RWMutex 的优势只在"持锁时间长 + 读者多"才显现。

项目里 `CoverCache` 用 `RWMutex`：cache hit 频率远高于上传，多个 webhook 并发读 cache 不该互相阻塞。

### "持有 state 的 struct + 锁"——Go 写线程安全组件的标配

Go 没有 `synchronized class` 关键字（Java）也没有 GIL（Python）。需要并发安全的有状态组件，**自己用 mutex 包**：

```go
type SafeXxx struct {
    mu     sync.Mutex      // 或 sync.RWMutex
    state  someStateType
}

func (s *SafeXxx) DoSomething() {
    s.mu.Lock()
    defer s.mu.Unlock()
    // 读写 s.state
}
```

stdlib 里大量例子：`sync.Map`、`bytes.Buffer`、`expvar.Map`。模式都一样：**字段第一个放 `mu sync.Mutex`，所有方法 `defer mu.Unlock()` 防遗漏**。

记住对照：
- **无状态组件**（如 `*notion.Client`、`*fanjiao.Client`）：方法只读 receiver 字段、内部用 `*http.Client`（自身并发安全）→ **不需要锁**。
- **有状态组件**（如 `*CoverCache`、计数器、连接池）：方法读写共享字段 → **必须锁**。

### `singleflight` —— 同 key 并发调用折叠成一次（2026-06-17）

锁防的是"两个 goroutine 同时改一份内存"；`singleflight` 防的是"两个 goroutine
都做同一件昂贵的外部活儿"。两个互不替代。

`CoverCache.Upload` 的例子：

```go
type CoverCache struct {
    mu      sync.RWMutex
    entries map[string]string
    // ...
    sf singleflight.Group  // 按 canonical URL 去重
}

func (c *CoverCache) Upload(ctx context.Context, srcURL, baseName string) (string, error) {
    canonical := canonicalizeURL(srcURL)

    v, err, _ := c.sf.Do(canonical, func() (any, error) {
        // 这里是"查缓存→失败则上传→写缓存"全套流程
        // 同一时刻同 canonical 最多一个 goroutine 跑这个函数, 其他等结果
        return c.uploadInternal(ctx, canonical, baseName)
    })
    if err != nil {
        return "", err
    }
    return v.(string), nil
}
```

`sf.Do(key, fn)` 的语义：

- 同 key 第二次以上的调用，**不会真跑 fn**，等第一次跑完后拿同样的 (val, err)。
- 不同 key 的调用，互不阻塞。
- 返回 `(val any, err error, shared bool)`。`shared==true` 表示这次调用复用了别人的结果。

为什么仅靠 mutex 不够：mutex 是"互斥访问内存"，但 `UploadFileFromURL` 是网络调用，
不会读写 `entries`，套 mutex 只是把上传过程变成串行——同 key 的并发调用还是会**各发各的网络请求**，
Notion 那边收到两次创建请求，产生两个 `file_upload_id`，第一个变孤儿。

singleflight 直接让第二次调用根本不发请求，复用第一次的返回值。

什么场景用：

- **写穿型缓存**：缓存 miss 时去拉/算昂贵东西，担心同时多次拉。本项目的 cover 上传是典型。
- **接口防抖**：上游 API 慢 + 同 query 高频并发（推荐系统、配置加载）。
- **不适合写时序敏感的场景**：sf 不保证 fn 的执行时机或并发性，只保证"同 key 不会同时跑两次 fn"。

跟 `sync.Once` 对比：`sync.Once` 是"整个进程生命周期只跑一次"；`singleflight` 是"同一时刻只跑一份，
跑完了下次调用还会再跑"。第一次上传完后过 1 小时，第二次 Upload 又是新的一次 sf.Do，
会进 fn（这次走 cache hit 快速返回）。

---

## HTTP 服务端

> 在改写 `app/api/routes.py` 时记录。

### 阶段 1：标准库 `net/http`（2026-04-20）

最小可运行服务三件套：

```go
mux := http.NewServeMux()
mux.HandleFunc("/path", handler)
srv := &http.Server{Addr: ":5050", Handler: mux, /* 超时 */}
srv.ListenAndServe()
```

- handler 签名固定：`func(w http.ResponseWriter, r *http.Request)`
  - `w`：往响应里写。`fmt.Fprintln(w, "...")` 写文本；`json.NewEncoder(w).Encode(v)` 写 JSON。
  - `r`：请求对象（URL、header、body）。
  - **没有返回值**——出错改 `w.WriteHeader(...)` + 写 body，不是 `return error`。
- `ListenAndServe` 是阻塞的，正常永不返回；返回必然出错，惯用 `log.Fatal(err)` 包。

### 三个 Go 惯用法 vs Python 直觉

| 场景 | "看着能跑"的写法 | 惯用 Go |
|---|---|---|
| 路由注册 | `http.HandleFunc("/", h)`（写进全局 `DefaultServeMux`） | `mux := http.NewServeMux()` 自己持有 |
| 启动服务 | `http.ListenAndServe(":5050", mux)` | `&http.Server{Addr, Handler, ReadTimeout, WriteTimeout, IdleTimeout}` |
| handler 要访问外部状态（如 `startTime`） | 提成包级变量 | **闭包**：在 `main()` 里写匿名函数，自然捕获局部变量 |

**为什么避开全局 `DefaultServeMux`**：它是包级全局变量，任何 import 了 `net/http` 的依赖都能往里塞路由（包括标准库的 `net/http/pprof`）——测试和审计都很难。

**为什么必须设超时**：默认 `http.Server` 没超时，一个慢客户端能挂住连接耗尽资源。三件套：`ReadTimeout`、`WriteTimeout`、`IdleTimeout`。

### `encoding/json` 第一次用（2026-04-20）

- struct 字段**必须大写开头**才能被序列化——小写字段对 JSON 包不可见，输出会缺字段。
- 字段名转换用 **struct tag**：`` `json:"status"` ``（反引号包起来，不是双引号）。
- 写 JSON 响应推荐 **流式写法**，不要先 `json.Marshal` 再 `w.Write`：
  ```go
  w.Header().Set("Content-Type", "application/json; charset=utf-8")
  json.NewEncoder(w).Encode(resp)
  ```
  少一次内存拷贝，且 `Encoder` 自动在末尾加换行。

### 版本号常量

- Python 版要花一个函数 `_detect_version()` 去读 `pyproject.toml`——因为 Python 元信息和源码分离。
- Go 直接 `const appVersion = "0.1.0"`。如果要 build 时注入：
  ```bash
  go build -ldflags "-X main.appVersion=$(git describe --tags)" ./cmd/server
  ```
  `-X` 在链接期把指定包的字符串变量改写成新值。

### Middleware 套娃的调用链 —— `w, r` 从哪来（2026-04-22）

这是 Go Web 最绕但最核心的一点：handler 套了好几层 middleware，`w, r` 仿佛凭空出现在每层的参数里。**其实它们由 `net/http` 内部创造，通过 `srv.Handler.ServeHTTP(w, r)` 这一入口送入业务代码**，然后沿嵌套链一路往下传。

#### 完整调用链（从 TCP 连接到业务 handler）

```
① TCP 客户端发 POST /webhook-album
    │
    ↓  （net/http 内部）
② net/http 里 (conn).serve(ctx) 循环：
    - 读 socket 字节流，解析成 *http.Request        ←── r 在这里诞生
    - 构造 *http.response 实现 ResponseWriter       ←── w 在这里诞生
    │
    ↓
③ net/http 内部调：srv.Handler.ServeHTTP(w, r)     ←── ✨ 唯一入口 ✨
    │  （srv.Handler 就是你在 main.go 里写的 server.Handler() 返回的那个）
    ↓  ——从这行开始，w, r 进入你的业务代码——
🧑 最外层：LogRequests 返回的 handler
    - 包装 w → rw (statusRecorder)
    - 调 next.ServeHTTP(rw, r)，next = mux
    │
    ↓
🧑 mux.ServeHTTP(rw, r) —— 按路径匹配，找到注册的 wrapped handler
    - 调 wrapped.ServeHTTP(rw, r)
    │
    ↓
🧑 VerifyAPIKey 返回的 handler
    - 校验 key
    - 调 next.ServeHTTP(rw, r)，next = 业务 handler
    │
    ↓
🧑 handleWebhookDataSource(rw, r) —— 业务逻辑终于跑
```

**关键**：整条链上传的是**同一对 w 和 r**（或包装版本）。每层 middleware 都是"在 ServeHTTP(w, r) 接口上套一层壳"——本身也实现了同一接口，所以可以无限嵌套。

#### 那"第一次调 ServeHTTP"的代码在哪

在 Go stdlib 的 `src/net/http/server.go`，简化版：

```go
// net/http 内部
func (sh serverHandler) ServeHTTP(rw ResponseWriter, req *Request) {
    handler := sh.srv.Handler
    if handler == nil { handler = DefaultServeMux }
    handler.ServeHTTP(rw, req)   // ✨ 这一行把 w, r 送进你的代码
}
```

你在 `cmd/server/main.go` 写的：

```go
srv := &http.Server{
    Handler: server.Handler(),  // ← 这一行：告诉 stdlib "以后 w, r 都喂这个"
}
```

就是**交接点**——从此 stdlib 每来一个请求都调 `server.Handler().ServeHTTP(w, r)`。

#### 自己验证的方法

在 middleware 和业务 handler 里都打 `r` 的指针：

```go
slog.Info("layer X", "r_ptr", fmt.Sprintf("%p", r))
```

跑一次请求，各层日志里 `r_ptr` 会**一模一样**——证明是同一个 `*Request` 指针在传递，不是每层造新对象。

#### 为什么是"同一对 w, r"

因为 `http.Handler` 接口签名是固定的：

```go
type Handler interface {
    ServeHTTP(ResponseWriter, *Request)
}
```

**所有层都实现这个接口**，所以所有层都能用同一对 `(w, r)` 参数。middleware 的工作就是"在调 next 前后加逻辑"——不会创造新的 w/r（除非故意包装，如 `statusRecorder` 包 `w`）。

这是 **decorator pattern 的经典 Go 实现**：每层同类型、可无限嵌套、stdlib 只认最外层。

#### `chain()` 组合器

手写嵌套：

```go
// 啰嗦：从里到外反着写
handler = VerifyAPIKey(key)(RateLimit(100)(CORS()(myHandler)))
```

用 chain：

```go
// 顺序 = 请求进入顺序，从左到右
stack := chain(CORS(), RateLimit(100), VerifyAPIKey(key))
handler = stack(myHandler)
```

`chain(A, B, C)` 返回一个新的 `Middleware`，等价于 `A(B(C(final)))`。代码：

```go
func chain(mws ...Middleware) Middleware {
    return func(final http.Handler) http.Handler {
        // 从右往左套——让请求进入顺序和书写顺序一致
        for i := len(mws) - 1; i >= 0; i-- {
            final = mws[i](final)
        }
        return final
    }
}
```

**只有一个 middleware 时 `chain` 是多余的**（`chain(A)(h)` == `A(h)`）——预留给将来加多层用。

#### 参数名约定

- `w` = "writer"，`http.ResponseWriter` 接口（**不带 `*`**，接口本就是引用语义）。
- `r` = "request"，`*http.Request` struct 指针（**带 `*`**，避免拷贝）。
- `next` = 中间件里对"下一层 handler"的惯用名。传给下一层时写 `next.ServeHTTP(w, r)`。

### 入站 ctx 不要直接喂给出站请求（2026-05-30）

线上踩到的：Notion 按钮点 `/webhook-album`，14 秒后日志报
`update notion: ...: context canceled`、HTTP 502，**但 Notion 页面其实更新成功了**。

原因链：
1. handler 写 `ctx := r.Context()`，把入站请求的 ctx 一路传给下游 fanjiao + Notion 调用
2. Notion 按钮硬超时 ~10s，到点直接关掉到我们的 TCP 连接
3. Go `http.Server` 检测到客户端断连，**自动 cancel `r.Context()`**
4. 此时下游 `http.Client.Do` 看到 `ctx.Done()`，立刻 abort → `context canceled`
5. **但** PATCH 请求体可能已经发完，Notion 服务端照样写了数据库，只是没法把 200 回给我们

教训：**入站 ctx 表示"客户端还在等"，不代表"业务该不该继续"**。
按钮型 webhook 这种"打了就跑"的场景，下游必须解耦：

```go
// 保留 ctx 里的 values (slog trace、deadline 等), 屏蔽 cancel 信号
ctx, cancel := context.WithTimeout(
    context.WithoutCancel(r.Context()),   // Go 1.21+
    2*time.Minute,                         // 自己兜底超时
)
defer cancel()
```

`context.WithoutCancel` 是 Go 1.21 加的，专治这种场景。之前要自己 `context.Background()` + 手动复制 values，麻烦且容易漏。

进阶玩法：直接 `202 Accepted` 立刻返回 + `go func() { ... }()` 异步跑。代价是按钮拿不到"业务失败"的反馈，只能看日志。

Python 版没这问题——FastAPI 默认 worker 不会因为客户端断连就 cancel handler。Go 的 `net/http` 默认更严格，反映了语言对资源回收的态度差异。

### 同一规则散在 4 个 handler → 中间件吸上去（2026-06-17）

上面的 `context.WithoutCancel + WithTimeout` 三行原本贴在每个 webhook handler 顶部，
有 4 份。补 webhook 时少抄一份就漏掉了，规则会"漂"。

把它升级成中间件，规则集中到一处：

```go
// internal/api/middleware.go
func DecoupleContext(timeout time.Duration) Middleware {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
            defer cancel()
            next.ServeHTTP(w, r.WithContext(ctx))  // 关键：替换 r 的 ctx
        })
    }
}
```

挂在路由层：

```go
webhook := chain(VerifyAPIKey(s.cfg.APIKey), DecoupleContext(2*time.Minute))
mux.Handle("POST /webhook-album", webhook(http.HandlerFunc(s.handleAlbum)))
// ...
```

handler 里只剩 `ctx := r.Context()` 一行——下游`s.notion.UpdatePage(ctx, ...)`
拿到的就是已被中间件替换过的派生 ctx，一路透传出去。

要点：

- **`r.WithContext(ctx)` 是 net/http 标准做法**，不会改原 `*Request`，返回带新 ctx 的浅拷贝。
  middleware 用这个 idiom 装饰 ctx 是最常见的玩法之一（认证带 user info、tracing、超时…都靠它）。
- **要给"有出站调用"的路由挂，纯本地 handler 不需要**。`/webhook-debug` 只 echo
  payload 不调上游，给它套 2 分钟超时反而把语义弄糊涂——所以分了 `authOnly` 和
  `webhook` 两条 chain。这是中间件粒度判断的好例子：不是越通用越好，要看路由实际需要。
- **DRY 不只是省代码，更是规则集中**。下次想把超时从 2 分钟调成 1 分钟，或者加个
  panic recovery，只动 `DecoupleContext` 一处；之前要把 4 个 handler 全抄一遍才不会漂。

类似的同包小重复（错误响应 `map[string]string{"status":"error", "message": ...}` 散布了
~10 处）也一并抽成 `writeError(w, status, msg)` 帮手——规则集中 + 拼错字段名（"stauts"
之类）的隐患归零。判定标准是"规则散落在多处 vs 工具集中在一处"，不是简单的代码行数。

### 要不要换 gin？——框架选型的判断依据（2026-11-23）

结论：**本项目不换**。Go 1.22 起 `ServeMux` 原生支持 `"POST /webhook-album"` 这种 method+path
模式和 `{id}` 路径参数——这曾是大家上 gin/chi 的头号理由，现在 stdlib 已经覆盖。

| gin 带来的 | 本项目里的 stdlib 等价物 |
|---|---|
| `r.Group("/", auth, decouple)` | `chain(...)`，8 行 |
| `c.JSON(code, gin.H{...})` | `writeJSON` / `writeError`，~10 行 |
| `ShouldBindJSON` + `binding:"required"` | `decodeWebhookPayload` + 手写字段检查（错误文案更可控） |
| `gin.Recovery()` | net/http 本身就会 recover handler panic（只是不回 JSON 500） |
| 路由性能 | 无意义：瓶颈是 Fanjiao/Notion 网络 + 3s 轮询，QPS 以"每分钟几次"计 |

什么时候 gin 才值得：几十上百个路由 + 大量路径参数、表单/查询参数校验很重、HTML 模板渲染、
团队已有 gin 约定。

**换 gin 最容易踩的坑：`*gin.Context` 不是 `r.Context()`**。`gin.Context` 实现了
`context.Context`，但默认 `ContextWithFallback == false`——它的 `Done()`/`Value()` **不**
转发到请求 ctx。如果把 `c` 直接传给 `fjService.FetchAlbumPackage(c, ...)`，
`DecoupleContext` 设的 2 分钟超时和 slog 的 ctx values 全丢了，出站请求变成"无超时"。
正确做法是一律传 `c.Request.Context()`，中间件里用 `c.Request = c.Request.WithContext(ctx)` 替换。

Python 对照：类似 "Flask 够用为什么还要上 Django"——框架不是越重越好，看路由规模和需要的电池。

> 后续：用户为了给以后更复杂的后端打基础，在 `feat/gin` 分支上把 `internal/api` 移植到了 gin
> （学习目的，`main` 保持 stdlib）。移植笔记见下一节。

### 阶段 2：gin 移植笔记（2026-11-23，`feat/gin` 分支）

**1. 一切都还是 `http.Handler`。** `*gin.Engine` 实现了 `ServeHTTP`，所以 `main.go` 的
`http.Server{Handler: server.Handler()}`、超时、优雅退出、测试里的 `h.ServeHTTP(rr, req)` 一行没改。
框架只是 `http.Handler` 的一种实现——这是 Go Web 生态能互通（中间件、httptest）的根本原因。

**2. handler 签名：`func(c *gin.Context)`。** `c` 一身兼两职：

| stdlib | gin |
|---|---|
| `r.Header.Get("K")` | `c.GetHeader("K")` |
| `r.URL.Query().Get("k")` | `c.Query("k")` |
| `json.NewDecoder(r.Body).Decode(&v)` | `c.ShouldBindJSON(&v)`（解码 + `binding` 校验） |
| `writeJSON(w, 200, v)` | `c.JSON(200, v)` |
| `r.Context()` | `c.Request.Context()` ⚠️ 不是 `c` |

**3. 中间件 = 切片 + 游标，不是函数嵌套。**

```go
func Timing() gin.HandlerFunc {
    return func(c *gin.Context) {
        start := time.Now()
        c.Next()                       // 跑完下游所有 handler 才返回
        slog.Info("done", "status", c.Writer.Status(), "took", time.Since(start))
    }
}
```

- `c.Next()` 之前 = 请求阶段；之后 = 响应阶段（洋葱模型）。
- `c.Abort()` / `c.AbortWithStatusJSON()` 把游标拨到末尾，**但不会 return**——后面要自己 `return`。
- `c.Writer.Status()` 直接拿状态码，stdlib 版要自己写 `statusRecorder` 包 ResponseWriter。
- 启动日志里的 `(5 handlers)` = 全局 2 个 + 组 2 个 + handler 本身 1 个。

**4. 路由组代替 `chain(...)`。**

```go
webhook := r.Group("/", requireKey, DecoupleContext(2*time.Minute))
{
    webhook.POST("/webhook-album", s.handleAlbum)   // 花括号只是普通代码块, 视觉分组
}
r.POST("/webhook-debug", requireKey, s.handleDebug) // 单路由挂中间件: 直接写在 handler 前
```

**5. `ShouldBind*` vs `Bind*`。** `Bind*` 失败会自动回 **纯文本** 400 并 Abort——响应形状不受控；
API 服务一律用 `ShouldBind*`，自己决定怎么回。校验错误是 `validator.ValidationErrors`
（一个 slice 类型），用 `errors.As(err, &verrs)` 捞出来，再按 `fe.StructNamespace()` 翻成人话。
`binding` tag 会**递归**检查嵌套 struct（`DataSourceWebhook.Data.ID`）。

**6. 改请求 ctx：直接替换 `c.Request`。**

```go
c.Request = c.Request.WithContext(ctx) // *gin.Context 全链共享, 下游自然看到
c.Next()
```

**7. Engine 默认值里的几个坑（全部在 `Handler()` 里显式设了）：**

| 默认 | 问题 | 我们的设置 |
|---|---|---|
| `HandleMethodNotAllowed = false` | 方法错回 404（stdlib `"POST /x"` 回 405） | `true` |
| `ContextWithFallback = false` | 把 `c` 当 ctx 传下游会丢超时/values | `true`（兜底，代码仍显式传 `c.Request.Context()`） |
| 信任所有代理 | `c.ClientIP()` 可被 `X-Forwarded-For` 伪造；debug 模式会警告 | `SetTrustedProxies(nil)` |
| `NoRoute` 回纯文本 | 404 响应形状和其它错误不一致 | `r.NoRoute(...)` / `r.NoMethod(...)` 回 JSON |
| `gin.Default()` | 自带 `gin.Logger()`（非 slog）+ `gin.Recovery()` | 用 `gin.New()` 自选 |

**8. 模式是全局变量。** `gin.SetMode(gin.ReleaseMode)` 必须在 `gin.New()` 之前——放 `main`；
测试里在 `TestMain` 设 `gin.TestMode` 静音路由表打印。debug 模式启动时打印的路由表很适合学习时看。

**9. 行为差异：** stdlib 的 `"GET /"` 是**前缀匹配**（`GET /anything` 都落到 index），
gin 的 `/` 是精确匹配，未知路径回 404——这次移植顺带"修正"了。

**10. 依赖代价看得见：** `go.mod` 新增 2 个直接依赖（gin + validator）+ ~28 个间接依赖
（sonic、quic-go、mongo-driver/bson……）。`go mod tidy` 后 `go.sum` 多了约 90 行。

Python 对照：`c.Next()` ≈ Starlette 中间件里的 `response = await call_next(request)`；
`r.Group(..., mw)` ≈ FastAPI `APIRouter(dependencies=[Depends(verify_key)])`；
`binding:"required"` ≈ Pydantic 的必填字段（但 Go 只在你调 `ShouldBind*` 时才校验）。

---

## HTTP 客户端

> 在改写 `app/clients/fanjiao.py` 时记录。

- 复用一个 `*http.Client`（带 `Timeout`），不要每次新建。
- 默认 `http.Client{}` 没有超时，**生产代码必须设置 Timeout**。
- _待补充：MD5 签名、Header 设置、URL 构造_

---

## JSON 与 struct tags

> 在改写 Pydantic 模型时记录。

- struct tag：``json:"field_name,omitempty"``
- 字段必须 **大写开头** 才能被 `encoding/json` 序列化/反序列化（导出）。
- 可选字段用指针（`*string`）或 `omitempty`，区分"零值"与"未设置"。

### 反序列化到嵌套 struct（2026-04-20）

**基本规则**：
- 反引号 struct tag `` `json:"xxx"` `` 定义 JSON 键 ↔ struct 字段的映射
- **多余字段自动忽略**（Go 默认宽松；Pydantic 默认严格——对立）
- **缺失字段填零值**（int→0, string→"", 指针→nil, slice→nil）
- 区分"缺失"和"零值"：用指针（`*string`），`nil` 表示缺失

**`time.Time` 直接接 RFC3339**：
```go
PublishDate time.Time `json:"publish_date"`  // "2026-04-20T10:11:22+08:00" 自动解析
```
非标准格式需自定义类型并实现 `UnmarshalJSON`。

### 给 struct 加方法表达业务语义

API 返回的原始 0/1 不要让调用方直接比：
```go
func (a *Album) IsFinished() bool { return a.IsOver == 1 }
```
调用方写 `album.IsFinished()` 而不是 `album.IsOver == 1`。小成本，代码更自解释。

### 泛型 envelope 处理共用响应外壳

Fanjiao 三接口都是 `{code, message, data}`，只 `data` 类型不同：

```go
type envelope[T any] struct {
    Code    int    `json:"code"`
    Message string `json:"message"`
    Data    T      `json:"data"`
}

var env envelope[Album]    // Data 是 Album
```

Go 1.18+ 泛型。没泛型时只能 `data any` 后强转，丑且不安全。

**实例化语法**：`envelope[Album]` 把类型参数 `T` 替换成 `Album`，等价于展开后的具体类型。类比：`[]int`、`map[string]int` 都是这种"类型工厂"的表达方式。

### struct 像"过滤模板"——只保留声明过的字段

`json.Decode` 解码时：
- JSON 有、struct 有 → 填进去
- JSON 有、struct **没** → **丢掉**（默认宽松，不报错）
- JSON 没、struct 有 → 填**零值**（`int=0` / `string=""` / `slice=nil` / `time.Time=0001-01-01...`）

想改成 Pydantic 那种"多余字段报错"的严格模式：
```go
dec := json.NewDecoder(r)
dec.DisallowUnknownFields()
```

**区分"JSON 里字段缺失"和"值是零"**：字段声明成指针（`*int`），`nil` 表示缺失，`*p == 0` 表示真实零值。

### 客户端惯例：只返回业务数据，不返回 envelope

```go
func (c *Client) FetchAlbum(...) (*Album, error) {
    var env envelope[Album]
    c.fetch(..., &env)
    if env.Code != 0 { return nil, fmt.Errorf(...) }
    return &env.Data, nil
}
```
协议细节（code/message 判别）封装在客户端内部；上层调用者只看业务数据 or error。

---

## 文件 IO 与持久化

> 写 `internal/notion/cover_cache.go` 时总结（2026-04-27）。

### 标配套路：`.tmp + rename` 原子写

把"内存里的状态"持久化到磁盘文件时，**绝不要直接 `os.WriteFile(path, data, ...)`**。原因：

```
WriteFile 内部：
  open(path, O_WRONLY|O_CREATE|O_TRUNC)   ← 文件被截断为 0 字节
  write(data)                              ← 进程在此刻挂掉就完了
  close()
```

如果进程在 write 中途被 kill / Ctrl+C / 断电，磁盘上的文件**只剩前面一截字节**——下次启动 `json.Unmarshal` 直接报错，整份缓存丢光。

**正确做法：先写临时文件，再 rename 覆盖**。

```go
func (c *CoverCache) flushLocked() error {
    data, err := json.MarshalIndent(c.entries, "", "  ")
    if err != nil { return err }

    tmp := c.path + ".tmp"
    if err := os.WriteFile(tmp, data, 0o644); err != nil {
        return err
    }
    return os.Rename(tmp, c.path)   // ← 原子操作
}
```

中途挂掉的两种状态：

- 写 `.tmp` 写到一半 → `.tmp` 是垃圾，**`c.path` 还是上次的有效内容**，没坏。
- `Rename` 是**单一系统调用**——POSIX 保证它要么成功（指向新内容）要么失败（指向旧内容）。**没有"半完成"中间态**。

NTFS / Windows 也基本保证（`MoveFileEx` + `MOVEFILE_REPLACE_EXISTING`）。Go 的 `os.Rename` 跨平台都按这个语义处理。

### 这是 Unix / Go 社区的标配

**几乎所有"持久化状态到文件"的代码**都用这套路：

- 配置热重载（reloader 写完临时文件再 rename）
- log rotation（先写新文件，rename 替换）
- 数据库（SQLite 的 WAL → main DB 切换）
- 缓存持久化（本项目的 CoverCache）
- atomic publish 任何东西

**记住一个心智模型**：「文件名」是**指针**，rename = "切换指针指向"。直接覆写文件是修改指针指向的内容（中途可能被打断）。

### 文件权限：八进制字面量 `0o644`

```go
os.WriteFile(tmp, data, 0o644)   // 推荐: 0o 前缀（Go 1.13+）
os.WriteFile(tmp, data, 0644)    // 老写法: 容易被误读为十进制
```

`0o644` = `rw-r--r--`（owner 读写 / group 读 / others 读）。

`0o` 前缀是 **Go 1.13** 加的——和 `0x`（十六进制）、`0b`（二进制）成系列，明确告诉读者"这是八进制"。`0644` 老写法也合法但有歧义（C 的传统）。**新代码统一用 `0o644`**。

### 锁与刷盘的耦合

`flushLocked()` 名字里带 `Locked` 是 Go 圈惯例——**告诉调用方"我假设你已经持锁了"**：

```go
func (c *CoverCache) Set(k, v string) error {
    c.mu.Lock()
    defer c.mu.Unlock()
    c.entries[k] = v
    return c.flushLocked()      // 锁内 IO
}

func (c *CoverCache) flushLocked() error {
    // 不要在这里加 c.mu.Lock()——会死锁
    // 假设调用方已持有 c.mu
    ...
}
```

类似 stdlib 的 `unexportedXxxLocked` 命名约定（如 `sync.Map` 内部）。

**取舍**：把文件 IO 包进锁里——简单，但 IO 期间其他读 / 写都得等。我们的写频率低、文件小（几十 KB），可以接受。如果将来文件大到刷盘要 100ms+，再考虑：先 lock 改 map → unlock → goroutine 异步刷盘。

### `os.IsNotExist` 处理"文件不存在"

启动 cache 时：

```go
data, err := os.ReadFile(path)
if err != nil {
    if os.IsNotExist(err) {
        return c, nil   // 第一次跑——空 cache 是合法的
    }
    return nil, fmt.Errorf("read cache file %s: %w", path, err)
}
```

`os.IsNotExist(err)` 区分"文件不存在"（正常初次启动）与"权限错 / 磁盘错 / 路径错"（致命）。**不要 `if err == os.ErrNotExist`**——`ReadFile` 返回的可能是包装过的错误（`*PathError`），直接 `==` 不工作。`os.IsNotExist` 内部用 `errors.Is` 解包，万无一失。

> 同类伙伴：`os.IsExist`、`os.IsPermission`、`os.IsTimeout`。Go 1.13+ 也可以直接 `errors.Is(err, fs.ErrNotExist)`——更通用，新代码两种都见得到。

---

## 配置与环境变量

- 读 `.env`：`github.com/joho/godotenv`，`godotenv.Load()`。
- 取值：`os.Getenv("KEY")`，建议在启动时读一次填进 `Config` 结构体，避免每次 `os.Getenv`。
- 与 Python 不同：Python 版用 `@property` 在每次访问时校验；Go 版建议在启动时一次性校验，缺失即 `log.Fatal`。

---

## 分层与职责

> 改写 Fanjiao audio 时总结（2026-04-22）。

**原则**：client 层只负责和 API 讲话（一个方法 ↔ 一个 endpoint，返回 API 原样给的东西），业务筛选/组合放上一层（service 或独立 helper）。

### 为什么 `FetchAudios` 不按 `audio_id` 筛选

Fanjiao 的 `/audio` 接口不支持按 ID 过滤，返回的是整张专辑下所有音频（预告 / 主题曲 / 正片混在一起）。Python 版的分层是这样：

| 层 | 职责 |
|---|---|
| `FanjiaoAudioClient.fetch_audio(album_id)` | 发请求，返回 raw dict |
| `FanjiaoAudioService._extract_audio_data(raw, audio_id)` | 按 id 筛出目标那一集 |

client 保持对称（`FetchAlbum` / `FetchCV` / `FetchAudios` 风格统一），业务逻辑（"我只要其中一集"）是上层调用方的事。

### Go 里的对应实现

```go
// client.go —— 只发请求，返回 API 原样的列表
func (c *Client) FetchAudios(ctx context.Context, albumID string) ([]Audio, error) { ... }

// audio.go / types.go —— 筛选 helper
func FindAudio(audios []Audio, audioID int) (*Audio, bool) {
    for i := range audios {
        if audios[i].AudioID == audioID {
            return &audios[i], true
        }
    }
    return nil, false
}
```

**三个要点**：

1. **`for i := range audios` 而非 `for _, a := range audios`**——`range` 出来的 `a` 是**副本**，`&a` 指向副本（且每轮被覆盖），不是切片里的原元素。要返回切片内元素的指针必须 `&audios[i]`。
2. **`(T, bool)` 查找签名**是 Go 惯用法，跟 `v, ok := m[k]`、`v, ok := x.(T)` 一致：
   ```go
   audio, ok := fanjiao.FindAudio(audios, 117658)
   if !ok { /* 没找到 */ }
   ```
3. **"未找到"不是 error**：找不到是正常业务结果，用 `ok=false` 表达；真的出错（网络挂了、JSON 解析失败）才返回 `error`。混用会让调用方分不清"系统错"和"数据没有"。

### 什么时候再抽一层 service

client 上层现在只有 `cmd/probe` 一个调用方，裸调 + 就地筛选够用。等到出现下列情况，再抽 `internal/fanjiao/service.go`（对应 Python 的 `app/services/`）：

- 多个 endpoint 要**并发**拉（Album + CV + Audios 一起上，用 `errgroup`）
- 有**组合逻辑**（拉完 Album 还要跑 description 解析，合并成一个聚合对象返给上层）
- 单元测试想对 client 打桩（service 接受 interface，测试里塞 fake）

YAGNI——没这些需求前不要提前抽。

---

## 日志

- 优先用标准库 `log/slog`（结构化日志，Go 1.21+）。
- 不要用 `fmt.Println` 当日志。

---

## 测试

> 在写 `description_test.go` 时总结（2026-04-22）。

### Go 测试是**内置**的，不装任何包

```bash
go test ./...                                 # 所有包
go test -v ./internal/fanjiao                 # verbose
go test -v -run TestParseDescription ./...    # 只跑某个 Test 函数
go test -v -run "TestParseDescription/空" ./...# 只跑某个子测试（支持前缀匹配）
go test -cover ./...                          # 覆盖率
go test -coverprofile=cover.out ./... && go tool cover -html=cover.out  # HTML 报告
```

对比 Python：`pytest` 是**第三方**，`testing` 包是 Go **stdlib**。不要一上来就装 `testify`——Go 圈默认鼓励手写 `if got != want { t.Errorf(...) }`，啰嗦是故意的。

### 文件和函数约定

- **文件名**：`xxx_test.go`（后缀，不是前缀）。测试文件和被测文件同目录。
- **package 选择**：
  - `package fanjiao`（同包，white-box）——能访问未导出函数，如 `splitDescription`。
  - `package fanjiao_test`（外部包，black-box）——只能用导出 API。放在同目录，编译成独立 test binary。
  - 绝大多数单元测试用同包写法。
- **函数签名**：`func TestXxx(t *testing.T)`——`Test` 前缀 + 大写首字母，参数固定 `*testing.T`。
- 其他特殊前缀：`BenchmarkXxx(b *testing.B)` 基准、`ExampleXxx()` 可执行文档、`FuzzXxx(f *testing.F)` 模糊测试。

### 失败 API

| API | 行为 |
|---|---|
| `t.Errorf(fmt, args...)` | 记录失败，**继续跑**后面的断言（多字段断言的默认选择） |
| `t.Fatalf(fmt, args...)` | 记录失败，**停**这个子测试（前置不满足、再跑会 panic 时用） |
| `t.Logf(fmt, args...)` | 只打日志，不算失败 |
| `t.Skipf(fmt, args...)` | 标记跳过（环境不满足时） |

没有 Python 那种 `assert got == want` 自动 diff——得自己写 `t.Errorf("X = %q, want %q", got, want)`。格式动词：

- `%q` —— 带引号字符串，**一定要区分空格/换行时用**
- `%d` —— 整数
- `%v` —— 默认格式
- `%#v` —— Go 语法表示（slice/map 显示成源代码形式）
- `%+v` —— struct 带字段名

### 比较

- 基础类型：`==` / `!=`。
- slice / map / 含 slice 的 struct：**不能直接 `==`**（编译报错或比指针），用 `reflect.DeepEqual(a, b)`。
- 想要富 diff：第三方 `github.com/google/go-cmp/cmp`——大型项目才值得引入。

### 表驱动（table-driven test）—— Go 的事实标准

```go
tests := []struct {
    name string
    in   string
    want int
}{
    {"正剧共5集", "正剧共5集", 5},
    {"中文数字", "正剧共十二集", 12},
}
for _, tc := range tests {
    t.Run(tc.name, func(t *testing.T) {
        if got := fn(tc.in); got != tc.want {
            t.Errorf("fn(%q) = %d, want %d", tc.in, got, tc.want)
        }
    })
}
```

**要点**：
- `t.Run("子名", func(t *testing.T){...})` 起子测试——日志带名字，`-run 父/子` 精确定位。
- 新增用例只改 `tests` 切片，不改循环体——这是惯用法的核心价值。
- **用 `[]struct{}` 而不是 `map[string]...`**：map 的 iteration order 随机，会导致失败时输出顺序不稳定，难 diff。

### 读测试输出

```
=== RUN   TestExtractEpisodeCount              # 父测试开始
=== RUN   TestExtractEpisodeCount/正剧共5集    # 子测试开始（t.Run 起的）
    description_test.go:102: extractEpisodeCount("正剧共三十五集") = 18, want 0
                         └─ 文件:行号 + t.Errorf 格式化后的消息
--- FAIL: TestExtractEpisodeCount (0.00s)      # 父测试结果（有子失败 → 父也 FAIL）
    --- PASS: TestExtractEpisodeCount/正剧共5集 (0.00s)
    --- FAIL: TestExtractEpisodeCount/正剧共三十五集 (0.00s)
FAIL                                            # 整个 package 失败
FAIL    github.com/.../internal/fanjiao   0.494s   # 包路径 + 耗时
FAIL                                            # 整个 go test 命令的退出码（≠0）
```

### setup / teardown

没有 `@pytest.fixture`，用更朴素的三件套：

- **局部变量**：测试函数顶上 `client := fanjiao.New(...)` 就行。
- **`t.Cleanup(func(){...})`**：注册结束时执行的清理函数，替代 teardown。`t.TempDir()` 自动配合 cleanup 删临时目录。
- **`func TestMain(m *testing.M)`**：整个包级别的 setup/teardown——少用。

### `t.Helper()` + fixture 函数（2026-05-18）

测试里抽公共"创建对象 / 准备目录"的代码到 helper 函数时，**一定加 `t.Helper()`**。它告诉 `testing` 包"我是辅助函数，失败请报告调用方的行号，不要报告我内部的行号"——少这一行，`t.Fatalf` 的错误指向 helper 里某一行，根本看不出是哪个测试用例的问题。

```go
func newTestCache(t *testing.T) (*CoverCache, string) {
    t.Helper()                              // ← 关键
    dir := t.TempDir()                      // testing 自动 cleanup
    path := filepath.Join(dir, "cover_cache.json")
    c, err := NewCoverCache(nil, path)      // client=nil 安全, 因为不调 Upload
    if err != nil {
        t.Fatalf("NewCoverCache: %v", err)  // 失败行号现在指向调用方 (TestX), 不是 helper 内部
    }
    return c, path
}

func TestSet_Get_Delete(t *testing.T) {
    c, _ := newTestCache(t)
    // ... 真正的断言 ...
}
```

对比 Python：`pytest fixture` 自动管 setup/teardown + 隐式注入；Go 是**显式调用** + `t.Helper()` 打标。冗余但透明——一眼能看出依赖关系。

### 文件 IO 测试: `t.TempDir()` + 读回磁盘验证（2026-05-18）

测涉及文件 IO 的代码（atomic write、缓存持久化等），套路三步：

1. **`t.TempDir()` 拿一个隔离目录**——每个测试独占，结束自动删，永远不污染 repo。
2. **跑被测代码**让它写文件。
3. **`os.ReadFile + json.Unmarshal` 读回来**，断言内容符合预期。

```go
func TestSet_PersistsAtomically(t *testing.T) {
    c, path := newTestCache(t)
    if err := c.Set("https://x.com/img?w=300", "upload-abc"); err != nil {
        t.Fatalf("Set: %v", err)
    }

    // 1) 磁盘上确实是合法 JSON
    data, _ := os.ReadFile(path)
    var got map[string]string
    if err := json.Unmarshal(data, &got); err != nil {
        t.Fatalf("disk content not valid JSON: %v", err)
    }
    if !reflect.DeepEqual(got, map[string]string{"https://x.com/img?w=300": "upload-abc"}) {
        t.Errorf("disk content mismatch: %#v", got)
    }

    // 2) .tmp 文件应该被 rename 清理掉, 不该残留
    if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
        t.Errorf(".tmp 残留")
    }
}
```

**为什么不直接调 `c.Get(...)` 验证而要读磁盘**：`Get` 走的是内存 map, 测不到刷盘逻辑。读磁盘才是验证"持久化真的发生了"。

### 不需要 mock：构造时用 `nil` 满足依赖（2026-05-18）

`CoverCache` 持有 `*Client` 用来调远程 API（仅 `Upload` 方法用）。`Get/Set/Delete/Len` 不解引用 client——所以**单测构造时直接传 `nil`** 就行，不必伪造 Client。

```go
c, _ := NewCoverCache(nil, path)   // OK, 测试不走 Upload 路径
c.Set("k", "v")                     // 安全, Set 内部不碰 client
```

Go 没有 Python 那种 `MagicMock()` 自动替身——但**如果某个依赖只在一部分路径用到，构造时塞 nil + 测试只覆盖不需要它的路径**就够了。要测真正用 client 的路径（如 `Upload`），下一步用 `httptest.NewServer` 起本地 fake HTTP server，把 `Client.httpClient` 指向它。

### 白盒测试：直接调 unexported 函数（2026-05-18）

测试文件在**同 package** (`package fanjiao` 而不是 `package fanjiao_test`) 时，可以直接调小写开头的私有函数：

```go
// internal/fanjiao/audio_description.go
func parseNames(s string) []string { ... }   // 小写 = unexported

// internal/fanjiao/audio_description_test.go
package fanjiao   // ← 同 package, 注意

func TestParseNames(t *testing.T) {
    got := parseNames("甲、乙")   // 直接调, 不走 import
}
```

这是 Go 测试**比 Python 更省事**的地方——Python 测私有 `_foo` 要么靠"约定不算私有"，要么用 `from module import _foo` 强拽。Go 同包内可见即可，零成本。

**什么时候用 `package xxx_test` 黑盒模式**：写"使用方代码"的测试（验证导出 API 的 UX）、避免循环依赖、example 文档测试。绝大多数单测用白盒（同包）就好。

### `httptest.NewServer`：测 HTTP 客户端（2026-05-20）

测一个调外部 API 的 client（如 `fanjiao.Client.FetchAlbum`）有两种思路：

| 思路 | 怎么搞 | 评价 |
|---|---|---|
| **接口替换**（gomock / testify） | 抽 `HTTPDoer interface { Do(*http.Request) (*http.Response, error) }`,prod 用真 client,test 注入 mock | Java/Python 老套路。Go 里**不推荐**——为了 mock 强行加抽象层,污染生产代码 |
| **httptest.NewServer**（Go 惯用） | 起一个**真**HTTP server,监听 ephemeral port,客户端 baseURL 指向它 | 测**真实协议栈**,client 代码不动,stdlib 自带 |

第一个套路是 Java 思维，Go 社区基本不用。第二个是 Go 的官方推荐。

**核心模板**：

```go
import "net/http/httptest"

func TestFetchAlbum_Success(t *testing.T) {
    // 1. 起 fake server, handler 把请求抓到闭包变量
    var gotReq *http.Request
    srv := httptest.NewServer(http.HandlerFunc(
        func(w http.ResponseWriter, r *http.Request) {
            gotReq = r
            _, _ = io.WriteString(w, `{"code":0,"data":{"name":"专辑"}}`)
        }))
    t.Cleanup(srv.Close)   // 比 defer 更语义化, testing 包识别 cleanup

    // 2. 构造一个 baseURL 指向 srv.URL 的 client
    //    同包测试可以直接 &Client{...} 改 unexported 字段
    c := &Client{httpClient: &http.Client{Timeout: 2 * time.Second}, albumURL: srv.URL, salt: "X"}

    // 3. 走业务调用, 然后断言响应解析 + 请求形状
    album, err := c.FetchAlbum(context.Background(), "12345")
    // ... assert album fields
    // ... assert gotReq.URL.RawQuery / gotReq.Header.Get("signature")
}
```

**4 个值得记住的点**：

1. **`httptest.NewServer` 起真 HTTP 服务**，监听一个随机 ephemeral port (`127.0.0.1:0` → OS 分配)，`srv.URL` 拿到形如 `http://127.0.0.1:54321` 的根。比 mock 接口更"真实"——测的是 HTTP 协议栈全链路（headers / status / body / TLS 都可以模拟）。

2. **请求抓快照模式**：handler 内只 `gotReq = r`，主测试函数返回后再断言。比在 handler 内 `t.Errorf` 清晰——失败行号对齐到当前 Test 函数，不在 handler 闭包里。⚠ 有 body 的请求（POST/PATCH）handler 内要 `io.ReadAll(r.Body)` 后再存，否则 body 关掉就没了。

3. **断言"两套独立实现互证"**：测 `client.sign` 的签名，**别**用 `client.sign(q)` 当 `want`——它就是被测对象。我自己再算一遍 `md5(q+salt)` 当 `want`，client 哪天写错了立刻能查出。

4. **`ctx` 真传到 HTTP 层的验证**：fake server `time.Sleep(200ms)`，ctx 50ms 超时；如果 client 没用 `NewRequestWithContext`，请求会傻等到 server 响应；用了的话，ctx 一到期，`http.Client.Do` 立刻返 `context deadline exceeded`。**这种"是否传 ctx"的 bug 极常见**，httptest 是验它的标准手段。

**Python 类比**：`httpx.MockTransport` / `responses` 库做类似的事，但需要装第三方包；Go stdlib `net/http/httptest` 自带，是测 HTTP 客户端的事实标配。

### 为可测性把 const baseURL 改成 Client 字段（2026-05-20）

写 `notion.Client` 测试时撞到：`baseURL` 是 package-level `const`，没法把它替换成 httptest server 的地址。

```go
// 改前 (不可测):
const baseURL = "https://api.notion.com/v1"
func (c *Client) do(...) { url := baseURL + path; ... }

// 改后 (可测):
const defaultBaseURL = "https://api.notion.com/v1"
type Client struct {
    ...
    baseURL string  // 生产 = defaultBaseURL; 测试 = srv.URL
}
func New(cfg *Config) *Client {
    return &Client{baseURL: defaultBaseURL, ...}
}
func (c *Client) do(...) { url := c.baseURL + path; ... }
```

**当 const 阻碍测试时，把它降级成"有默认值的字段"**——是 Go 里非常常见的可测性重构。生产代码行为不变（New() 自动填默认），但测试有了注入点。

**对比 Python**：Python 用 monkeypatch 改 module attribute 就能在测试里改 `BASE_URL`,生产代码不动；Go 静态强类型不让你 monkeypatch package const，所以把"可变"显式建模成字段。Go 强迫"可变性显式化"，是好事。

**反模式**：为了 mock 抽一个 `BaseURLProvider interface { BaseURL() string }`——Java 思维，过度抽象。Go 的答案永远是"加个字段"。

### PATCH/POST body 形状断言：`reflect.DeepEqual` on `map[string]any`（2026-05-20）

GET 没 body，只验 query 即可。PATCH/POST 必须**验请求体形状**——这是 client 把业务结构序列化对不对的关键。套路：

```go
// 1. handler 内解 r.Body
defer r.Body.Close()
var gotBody map[string]any
if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
    t.Fatalf("decode body: %v", err)
}

// 2. 构造期望形状, reflect.DeepEqual 比较
wantBody := map[string]any{
    "icon":       map[string]any{"type": "emoji", "emoji": "🎧"},
    "properties": map[string]any{"Name": ...},
}
if !reflect.DeepEqual(gotBody, wantBody) {
    t.Errorf("body = %#v\nwant   %#v", gotBody, wantBody)
}
```

**两个坑**：

1. **数字一律解成 `float64`**。`map[string]any` 反序列化 JSON 数字时,Go 的 `json` 包默认用 `float64`,不管你序列化前是 `int` 还是 `float`。所以期望值里写 `100` 会 fail(go 默认 `int`),要写 `float64(100)` 或干脆 `100.0`。

2. **JSON object 反序列化成 `map[string]any`,JSON array 成 `[]any`**。期望嵌套形状里这两个**不能混**:
   ```go
   // 错: title 的值是数组, 但写成了 map
   "title": map[string]any{"text": ...}
   
   // 对: 数组就是 []any
   "title": []any{ map[string]any{"text": ...} }
   ```

3. **数据形状要和被测代码精确一致**。比如以为 `Title("hello")` 产生 `{"type":"text", "text":{...}}`,实际只有 `{"text":{...}}`——一个字段写错整个 DeepEqual 就 fail。先 `t.Logf("%#v", gotBody)` 跑一遍打出来再写 want,比凭记忆猜可靠。

**替代方案**：单字段断言（`got["icon"].(map[string]any)["emoji"]`）。粒度细,但断言冗长。**核心字段用 DeepEqual,辅助字段单查**——折衷写法。

### 测轮询循环：不依赖 `time.Sleep` 的状态机覆盖（2026-05-20）

`WaitForFileUpload` 有 4 个退出条件:

```go
for {
    fu, _ := c.RetrieveFileUpload(ctx, id)
    switch fu.Status {
    case "uploaded": return fu, nil       // ① 成功退出
    case "failed":   return nil, error    // ② 失败退出
    }
    select {
    case <-time.After(pollInterval):      // ③ 等 3 秒再查
        continue
    case <-deadlineCtx.Done():            // ④ ctx 取消退出
        return nil, ctx.Err()
    }
}
```

直觉做法是"模拟 pending 3 次后变 uploaded",但那要 `9s × N` 测试时间。**更聪明**：所有 4 个退出路径**各写一个独立测试**,且都让 server 立即返回最终状态:

| 测试 | server 返回 | 触发的退出 | 耗时 |
|---|---|---|---|
| `_Uploaded` | `status: uploaded` | ① | < 1ms,不进 select |
| `_Failed` | `status: failed` | ② | < 1ms,不进 select |
| `_PendingCtxCancel` | `status: pending` (永远) | ④,ctx 100ms 超时 | 100ms |
| ③ 不测 | — | (`time.After` 是 stdlib,信它就行) | — |

`_PendingCtxCancel` 是关键点:它**走进了 select 块**——这就证明了 pending 分支真在轮询(不进 select 它根本走不到 ctx 退出)。

```go
ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
defer cancel()
start := time.Now()
_, err := c.WaitForFileUpload(ctx, "x")
// 关键: 验证耗时 < 1s, 证明 select 选了 ctx.Done(), 不是 poll 满 3s 再退
if time.Since(start) > 1*time.Second { ... }
```

**通则**：测一个循环时，**不要测"循环本身能转"**，测"循环每个退出路径都能正确退出"。time.After 这种 stdlib 原语本身有保证,不必再测。

---

## 踩坑与报错

> 模板：
> - **日期**：YYYY-MM-DD
> - **场景**：在做什么
> - **报错**：原始报错文本
> - **原因**：为什么会这样
> - **解决**：怎么修的 / 学到的规则

---

### Notion API 被 GFW TCP RST（2026-04-22）

- **日期**：2026-04-22
- **场景**：第一次跑 `cmd/notion_probe`，国内直连 `api.notion.com`
- **报错**：
  ```
  update page: send request: Patch "https://api.notion.com/v1/pages/...":
    read tcp 192.168.0.81:10388->208.103.161.1:443:
    wsarecv: An existing connection was forcibly closed by the remote host.
  ```
- **原因**：
  - `208.103.161.1` 是 Notion 前置 Cloudflare IP（真的）。
  - `wsarecv: forcibly closed by remote host` = Windows socket 收到 **TCP RST**。TCP RST 发生在 HTTP 请求还没进应用层之前——**连 Notion 服务器都没跟你讲话**。
  - 所以这既**不是代码 bug**，也**不是 token / page_id 错**——是 **GFW 对 `api.notion.com` 的阻断**。
  - Fanjiao API 能直连是因为 `rela.me` / `fanjiao.cn` 是**国内域名**，不受影响。这类陷阱专门针对 Notion、GitHub API 某些路径、OpenAI、Anthropic 等**境外服务**。

- **解决**：让 Go 走本地代理（Clash / V2rayN 等）

  Go 的 `http.DefaultTransport` 自带 `http.ProxyFromEnvironment`——**会自动读取 `HTTPS_PROXY` / `HTTP_PROXY` 环境变量**。`http.Client{Timeout: ...}` 没指定 Transport 时就用 DefaultTransport，所以 set 环境变量即可：

  ```powershell
  # PowerShell 临时（只影响当前会话）
  $env:HTTPS_PROXY="http://127.0.0.1:7890"   # Clash 默认 HTTP 代理端口
  $env:HTTP_PROXY="http://127.0.0.1:7890"
  go run .\cmd\notion_probe\main.go <page_id>
  ```

  长期可加到系统环境变量或 PowerShell profile。

- **学到的规则**：
  1. **不要把代理地址硬编码进代码** —— 生产部署会带着 `127.0.0.1:7890` 这种本地地址上线，必炸。走环境变量才对。
  2. **`http.Client` 默认就读 `HTTPS_PROXY`**，所以代码层 0 改动，只需要 shell 层加环境变量——这是 Go 的好设计（符合 "12-factor app"）。
  3. **`net.OpError` / `wsarecv: forcibly closed`** 是 Go 遇到 TCP RST 的典型错误形状——国内做跨境 API 时记住它，不要误判为代码 bug。
  4. Python 版能直连是因为它之前可能已经在系统级代理里走了。Go 不会自动继承你 IDE 或 Python 的代理配置——**shell 环境是独立的**。

---

## 部署与容器化 (Docker)

> 把 Go 服务打成镜像跑起来。重点是 Go 视角下"为什么这么写 Dockerfile"，不复述通用 Docker 概念。

### Go 容器化的天然优势

| | Python | Go |
|---|---|---|
| 部署单位 | 解释器 + venv + 源码 + C 扩展 | **单个静态二进制** |
| Runtime 镜像基底 | `python:3.x-alpine`（~50MB+ 还得装包） | `alpine`（~7MB）/ `distroless`（~2MB）/ `scratch`（0MB） |
| 启动时间 | uv/pip 解析依赖 + import | **直接 exec**（毫秒级） |
| 运行依赖 | libc + 解释器 + 第三方包 | **零** |

这是 Go 容器化最大的甜头：`go build` 就能产出"自带电池"的二进制，运行时镜像只是个 `ca-certificates + 一个文件` 的壳。

### 多阶段构建（multi-stage build）

容器化 Go 服务的"事实标准"形态——builder 阶段干编译，runtime 阶段只装产物：

```dockerfile
# ── Build stage ──
FROM golang:1.25-alpine AS builder
WORKDIR /src

# 只 COPY 依赖文件 → 利用 layer cache: 改业务代码不会重跑 go mod download
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux \
    go build \
        -trimpath \
        -ldflags="-s -w -X github.com/.../internal/api.appVersion=${VERSION}" \
        -o /out/server ./cmd/server

# ── Runtime stage ──
FROM alpine:3.20
RUN apk add --no-cache ca-certificates && \
    addgroup -S app && adduser -S -G app app
COPY --from=builder /out/server /app/server
USER app
EXPOSE 5050
ENTRYPOINT ["/app/server"]
```

为什么 `--from=builder` 这一行重要——**最终镜像不含源码、不含 go 工具链、不含 go.sum**，只有那个二进制。攻击面小、镜像小、传输快。

### `CGO_ENABLED=0` —— 静态编译的开关

Go 默认会用 cgo 链接系统的 `net` / `os/user` / DNS 解析等的 C 实现。一旦链了 libc，**你就把镜像锁死在 glibc / musl 兼容性问题里**——`golang:1.25-bookworm`（glibc）build 出的二进制丢到 `alpine`（musl）就跑不起来。

```bash
CGO_ENABLED=0   # 关掉 cgo, 走纯 Go 实现 (netgo, osusergo)
```

代价：纯 Go DNS 解析在某些极端配置下行为略有差别；但对 HTTP 客户端服务来说，**99% 的项目都该开 CGO=0**。开了之后产物可以丢 `scratch` / `distroless` / 任何 Linux 都能跑。

### `-ldflags` —— 把构建期信息焊进二进制

```bash
go build -ldflags="-s -w -X 包路径.变量名=值" ...
```

| flag | 作用 |
|---|---|
| `-s` | 去掉 symbol table（不影响 panic 调用栈，少量影响 pprof） |
| `-w` | 去掉 DWARF 调试信息（不能再 `dlv` 调试这个二进制） |
| `-X 'pkg.Var=str'` | 把 `pkg` 包里某个 `var Var string` 的值替换成 `str` |

`-s -w` 一起用通常砍掉一半体积——开发版本别开，生产版本随便开。

`-X` 的妙用：**注入 git 版本号 / build 时间** 到二进制里，不需要在代码里维护版本号常量：

```go
// internal/api/server.go
var appVersion = "dev"   // 缺省值, 直接 go run 时用。必须是 var！见下方踩坑
```
```bash
# 构建时覆盖
go build -ldflags="-X github.com/.../internal/api.appVersion=$(git describe --tags)" ./cmd/server
# 跑起来 /health 就返回 git tag, 不用改代码
```

> 注意：`-X` 只能改**包级、字符串类型的 `var`**（不能是 `const`），且必须用**全限定包路径**。

#### 踩坑：`-X` 打在 `const` 上静默无效（2026-12-02）

- **场景**：Dockerfile 一直传 `-X .../internal/api.appVersion=${VERSION}`，但 `appVersion` 声明成了 `const`。加 CI 自动构建镜像时才发现 `/health` 永远返回 `0.1.0`。
- **报错**：**没有**。编译、链接都不报错，也没有 warning——这是最坑的地方。
- **原因**：`const` 是编译期常量，编译器在每个使用处直接把值内联进去，链接期根本不存在一个"变量"可以给 linker 改写。`-X` 是 **linker** 的功能，只能改写数据段里的包级 `string` 变量。
- **验证**（最小复现）：
  ```go
  const version = "0.1.0"   // go run -ldflags "-X main.version=1.2.3" → 0.1.0 ❌
  var   version = "0.1.0"   // go run -ldflags "-X main.version=1.2.3" → 1.2.3 ✅
  ```
  注意别用 `grep 二进制` 验证：Go 会把整条 `-ldflags` 字符串记进 build info，`const` 版本的二进制里也能 grep 到注入值。
- **解决**：`var appVersion = "dev"`。
- **学到的规则**：要被 `-X` 注入的值一律 `var`；"静默无效"类配置要用**行为**验证（跑起来看输出），不能看构建日志。Python 没有对应概念——它的"常量"只是约定，没有编译期内联。

### `-trimpath` —— 不让二进制泄漏构建机器目录

默认 Go 二进制里 panic stack trace 会带绝对路径（`D:/Study/Go_study/YuriAudio2Notion-go/...`）。`-trimpath` 把它们替换成模块相对路径（`github.com/tsinglinrain/yuriaudio2notion-go/...`）——既保护构建机器隐私，也让两台不同机器构建出 byte-identical 的产物（reproducible build）。

### `.dockerignore` —— 给 build context "瘦身"

`docker build .` 会把当前目录的**全部**内容打包发给 docker daemon 当 "build context"。如果不做处理，几 GB 的 `.git` / 几百 MB 的 `YuriAudio2Notion/` Python 参考实现 / `node_modules`（如果有）都会被打包传输——慢，且容易把秘钥意外带进镜像。

`.dockerignore` 语法基本同 `.gitignore`，但作用范围是 build context：

```
.git
.env
*.local
YuriAudio2Notion/    # Python 参考实现, Go 镜像不需要
cover_cache.json     # 运行时缓存, 不该烧进镜像
README.md            # 文档, 镜像里没用
```

实测这个项目 build context 从 ~50MB 砍到 < 1MB。

### Layer 缓存的"先依赖后代码"套路

Dockerfile 的每一行 `RUN` / `COPY` 是一个 layer，docker build 会缓存。**只要某一层的输入没变，它和它后面没变的层都直接复用缓存**——这就要求把"变动频率低"的步骤放前面：

```dockerfile
COPY go.mod go.sum ./        # 依赖文件 (改得少)
RUN go mod download          # 下依赖 (慢)

COPY . .                     # 业务代码 (改得多)
RUN go build ...             # 编译 (中等)
```

如果颠倒成"先 COPY . . 再 go mod download"，那每改一个 `.go` 文件都会重跑 `go mod download`——分秒级 vs 毫秒级的差距。

### 非 root 用户

容器里默认是 root，逃逸出去就是宿主 root。生产镜像必须切到非特权用户：

```dockerfile
RUN addgroup -S app && adduser -S -G app app   # alpine 风格
USER app
```

`-S` = system 用户（无密码、无 home）。Go 服务不需要 home 目录，`-S` 就够。

### `WORKDIR` + 持久化 volume 的小套路

`internal/notion/cover_cache.go` 里 `NewCoverCache(client, "cover_cache.json")` 用的是相对路径——cache 文件落在**进程的 cwd**。Dockerfile 里把 `WORKDIR` 设到准备挂 volume 的目录，问题就解了：

```dockerfile
WORKDIR /app/data           # 进程 cwd 在这里
COPY --from=builder /out/server /app/server
ENTRYPOINT ["/app/server"]  # 二进制在 /app/server, 但 cwd 是 /app/data
```

```yaml
# compose.yml
volumes:
  - ./data:/app/data        # 宿主 ./data ↔ 容器 /app/data
```

跑起来 `cover_cache.json` 自动落在宿主 `./data/cover_cache.json`，容器重启不丢。**比起改代码加一个 `COVER_CACHE_PATH` env 变量更省事**（Go 这边一行不改）。

### `compose.yml` 里 `${VAR}` 自动从 `.env` 读

`docker compose up` 默认会读取**与 `compose.yml` 同目录的 `.env` 文件**做变量插值——不需要 `--env-file` 显式指。这意味着：

- 本地 `go run ./cmd/server` 用的那份 `.env`（`godotenv` 读取的）
- 和 `docker compose up -d` 用的环境变量

**是同一份文件**，无需二次维护。但要注意：`.env` 是**给 compose 做插值**的，不会自动注入到容器里——容器里的环境变量必须在 `environment:` 块里显式列出，用 `${VAR}` 语法引用：

```yaml
environment:
  NOTION_TOKEN: ${NOTION_TOKEN}    # ← 从 .env 读取并传进容器
  API_KEY: ${API_KEY:-}            # ← :- 提供 fallback (.env 没设时为空字符串)
```

### `HEALTHCHECK` —— 让 docker 知道容器"活着但没坏"

```dockerfile
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O- http://localhost:5050/health > /dev/null || exit 1
```

- `--start-period`：启动后这段时间内失败不计入"unhealthy"——给 Go 服务起 listener 留时间
- 用 busybox 的 `wget`（alpine 自带）而不是 `curl`（要 `apk add`）——能省一层依赖就省
- `/health` 端点本身是我们写的，handler 在 `internal/api/server.go:handleHealth`

`docker compose ps` 会显示 `healthy` / `unhealthy`；orchestrator (k8s/swarm) 也会用这个判断要不要重启。

### 多架构镜像：`$BUILDPLATFORM` + Go 交叉编译（2026-12-02）

CI 同时出 `linux/amd64` + `linux/arm64`（树莓派 / Oracle ARM / Apple Silicon 上的 Docker 都要 arm64）。BuildKit 自动提供一组 ARG：

| ARG | 含义 | CI 里构建 arm64 时 |
|---|---|---|
| `BUILDPLATFORM` | 跑构建的机器 | `linux/amd64` |
| `TARGETPLATFORM` / `TARGETOS` / `TARGETARCH` | 要产出的镜像平台 | `linux/arm64` / `linux` / `arm64` |

```dockerfile
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder   # builder 用本机架构跑
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build ...  # Go 自己交叉编译
```

- 不加 `--platform=$BUILDPLATFORM`：builder 阶段按目标架构跑，arm64 的 `go build` 整个在 QEMU 模拟里执行，慢 5~10 倍。
- 加了之后只有 runtime 阶段那条 `RUN apk add` 需要 QEMU，几秒钟。
- 能这么玩的前提是 `CGO_ENABLED=0`：纯 Go 交叉编译只要改两个环境变量；开了 CGO 就得配目标架构的 C 交叉工具链。Python 镜像做不到这点（wheel 里的 C 扩展得在目标架构上装）。

### GitHub Actions 自动构建推送（2026-12-02）

`.github/workflows/docker.yml`，Docker 官方 action 四件套：

| action | 作用 |
|---|---|
| `docker/metadata-action` | 从 git ref 算镜像 tag：tag `v1.2.3` → `1.2.3` / `1.2`；main → `latest`；所有 → `sha-xxxxxxx` |
| `docker/login-action` | 登录 Docker Hub（PR 时跳过——fork 来的 PR 拿不到 secret，也不该推镜像） |
| `docker/setup-buildx-action` (+ `setup-qemu-action`) | 多平台构建器 |
| `docker/build-push-action` | 构建 + 推送；`cache-from/to: type=gha` 把 layer cache 存在 GitHub Actions cache 里 |

- **不需要 `actions/checkout`**：build-push-action 默认用 Git context，BuildKit 直接按 commit 拉源码。
- **用户名放 `vars`、token 放 `secrets`**：secret 的值会在日志里全局打码成 `***`，用户名设成 secret 的话日志里镜像名都变成 `***/yuriaudio2notion-go`。
- **Docker Hub 用 Personal Access Token，不用密码**：可单独撤销、可限权限（Read & Write 够了）。
- 发版流程：`git tag v0.2.0 && git push origin v0.2.0` → CI 推出 `:0.2.0` `:0.2` `:latest`，`/health` 返回 `0.2.0`。

### 学到的规则

1. **Go 容器化默认开 `CGO_ENABLED=0`**——产物零依赖，runtime 选 alpine / distroless 都行。
2. **多阶段构建 + `--from=builder` COPY 二进制**——最终镜像不含源码和工具链。
3. **Dockerfile 把"变动频率低"的步骤放前面**（`go.mod` 比 `*.go` 改得少）——layer cache 命中率最大化。
4. **`-ldflags -X` 注入版本号**比在代码里维护常量更好——构建期信息别污染源码。
5. **`-trimpath` 默认开**——既保护构建机器隐私，又便于复现构建。
6. **`.dockerignore` 不是 nice-to-have**——没它，build context 会带上 `.git` / 参考实现 / 缓存等几百 MB 无关内容。
7. **`compose.yml` 用 `${VAR}` 插值，复用本地 `.env`**——一份配置走两个环境。
8. **持久化数据走 volume，不烧进镜像**——`cover_cache.json` 这类运行时状态绝不能提交到镜像层。
9. **生产镜像必须 USER 非 root**——`adduser -S` 一行的事。
10. **HEALTHCHECK 用 alpine 自带的 busybox `wget`**——少一个 `apk add curl`。
11. **`-X` 只认包级 `string` `var`**——打在 `const` 上静默无效，要跑起来验证。
12. **多架构镜像用 `FROM --platform=$BUILDPLATFORM` + `GOOS/GOARCH=$TARGET*`**——Go 交叉编译，不在 QEMU 里编。

---

### Docker 在 WSL 里凭据 helper `exec format error`（2026-05-18）

- **场景**：WSL Ubuntu 里第一次跑 `docker compose build`。
- **报错**：
  ```
  failed to solve: error getting credentials -
    err: fork/exec /usr/bin/docker-credential-desktop.exe:
    exec format error, out: ``
  ```
- **原因**：
  - `~/.docker/config.json` 里写着 `"credsStore": "desktop.exe"`——Docker Desktop 在 Windows 上初始化时写的, 同步到 WSL 后 `.exe` 后缀没改。
  - docker 客户端**发请求前固定查 credential helper**, 取 `credsStore` 值前缀拼 `docker-credential-`, 得到要执行的二进制名 `docker-credential-desktop.exe`。
  - **`.exe` = Windows PE 格式, Linux `execve` 拒绝执行 → `exec format error`**——这个错误码不是 "文件不存在", 而是 "文件在但不是当前 OS 的可执行格式"。
- **解决**：清空 `config.json`（你只拉公开 image, 不需要凭据）：
  ```bash
  echo '{}' > ~/.docker/config.json
  docker compose build
  ```
  Docker Desktop 的 "WSL Integration" 切上去**修不了这个**——它换了 daemon, 但 `~/.docker/config.json` 是 CLI 配置, 没被改。
- **学到的规则**：
  1. **`exec format error` 是 OS 级错误**, 见到第一反应"这二进制是不是给错操作系统的"。
  2. **Docker Desktop 跨 OS 边界共享 `config.json` 时, 路径 / 扩展名不会被翻译**——同步配置时小心。
  3. **公开 image 也会先查 credential helper**——helper 挂了, 连 `docker pull alpine` 都会炸。最小可用 `config.json` 就是 `{}`。

---

### 容器里 `127.0.0.1` 不是宿主机 `127.0.0.1`（2026-05-18）

- **场景**：docker 起来后跑 `curl /webhook-data-source`, 服务端日志显示连 Fanjiao / Notion 失败。
- **报错**：
  ```
  level=ERROR msg="fetch fanjiao"
    err="...: proxyconnect tcp: dial tcp 127.0.0.1:10809: connect: connection refused"
  ```
- **原因**：
  - 宿主 (WSL) 上 `HTTPS_PROXY=http://127.0.0.1:10809` 能用——WSL2 的 localhostForwarding 把 WSL `127.0.0.1` 桥到 Windows `127.0.0.1` (Clash 在那监听)。
  - 容器里 `127.0.0.1` 是**容器自己的 loopback**, 10809 端口没东西 → refused。
  - 容器和宿主是**两个 network namespace**, loopback 各自独立。
- **解决**：把 proxy 地址翻译成 `host.docker.internal`：
  - `compose.yml` 加 `extra_hosts: - "host.docker.internal:host-gateway"` (Linux 原生 docker 需要; Mac/Win Docker Desktop 自动有)
  - proxy 地址改 `http://host.docker.internal:10809`
  - **Clash 那侧要开"允许 LAN 连接"**——默认只接受来自 `127.0.0.1` 的请求, 来自容器 IP 的会被拒。
- **学到的规则**：
  1. **容器 network namespace 独立**——`localhost` / `127.0.0.1` 永远指容器自己, 跟宿主无关。
  2. **`host.docker.internal`** 是 Docker 提供的"宿主机"统一别名, 跨 OS 一致 (Linux 原生 docker 用 `extra_hosts: host-gateway` 申明)。
  3. **服务的"绑定地址" vs "可达性"是两件事**——Clash 绑 `127.0.0.1:10809` 表示**只接受本机请求**, 端口暴露给容器看到也拒。Allow LAN 改成 `0.0.0.0` 才能被容器调到。

---

### `.bashrc` 里的 `HTTPS_PROXY` 漏进了 compose（2026-05-18）

- **场景**：`.env` 里没设 `HTTPS_PROXY`, 但 `docker compose config` 看到容器拿到了 `http://127.0.0.1:10809`。
- **诊断神器**：
  ```bash
  docker compose config | grep -iE 'proxy'
  # 会输出最终插值后的 yaml, 一眼看清谁污染了 env
  ```
- **原因**：`compose.yml` 写 `${HTTPS_PROXY:-}`——这个插值的查找顺序是：
  ```
  shell 环境变量  >  .env 文件  >  fallback (:- 后面那块)
  ```
  `.bashrc` 里 `export HTTPS_PROXY=...` 让 shell env 有这变量, compose **先**捡到, 直接用了, **`.env` 都没机会被读**。
- **解决**：两种思路
  - **干净法**：换成 shell 不会污染的变量名, e.g. `${DOCKER_HTTPS_PROXY:-http://host.docker.internal:10809}`——`.bashrc` 没有 `DOCKER_HTTPS_PROXY`, 永远走 fallback (或显式从 `.env` 取)。
  - **直接覆盖**：`compose.yml` 不走插值, 硬写 `HTTPS_PROXY: http://host.docker.internal:10809`。
- **学到的规则**：
  1. **`docker compose config`** 是排查 compose env 的神器——看 `compose.yml` 源码看不出, 必须看插值后的最终 yaml。
  2. **shell env 优先级最高**——用户 dotfile 会"穿透" `.env` 流进容器。想隔离, 要么换变量名, 要么硬编码。
  3. **`${VAR:-default}` 是 fallback, 不是 override**——只在 VAR unset 或空时启用; 想强制覆盖必须不走插值。

---

### Go 的 3 层 HTTP timeout——server WriteTimeout 关连接但不停 handler（2026-05-18）

- **场景**：Notion `/file_uploads` 并发 POST 偶发失败, 客户端报 `Server disconnected without sending a response`, 服务端却继续把数据写进了 Notion。
- **报错**：
  - 客户端 (Python httpx): `httpx.RemoteProtocolError: Server disconnected without sending a response.`
  - 服务端日志: `level=WARN msg="upload album cover failed" err="...: context deadline exceeded (Client.Timeout exceeded while awaiting headers)"`
- **原因**——Go HTTP 有 **3 个独立的 timeout**, 任一触发都会断:

  | 层 | 字段 | 触发后的行为 |
  |---|---|---|
  | **server 层** | `http.Server.WriteTimeout` | 关 TCP 连接, **但不取消 handler goroutine**——handler 继续跑, 副作用照样产生 |
  | **client 层** | `http.Client.Timeout` | 整次请求 (DNS + 连接 + TLS + 写 + 读 header + 读 body) 的墙钟上限, 超时 client 主动断 |
  | **应用层** | `context.WithTimeout` | 通过 `http.NewRequestWithContext` 传给 client, 触发后 `client.Do` 返回 `context.DeadlineExceeded` |

- **这次实际发生**：
  1. handler 并发上传 3 个 cover, 每个调 `notionClient.UploadFileFromURL`
  2. `internal/notion/client.go` 里 `http.Client{Timeout: 15 * time.Second}` 太紧——并发 + 跨太平洋 RTT 抖动, 2 个 POST 接近 15s 被 client 自己掐断 → 日志 `Client.Timeout exceeded while awaiting headers`
  3. 同时 `cmd/server/main.go` 的 `Server.WriteTimeout: 60 * time.Second` 也踩——3 cover + 轮询 + Notion PATCH 偶尔超 60s, server 关连接
  4. Python 客户端 timeout=120s, 但 server 在 60s 已经 hung up → **响应再也送不出去** → 报 `Server disconnected`
  5. **但 handler 仍在跑**——partial 数据已经写到 Notion → 看起来"部分 cover 同步成功了"
- **解决**：每层都给宽
  ```go
  // cmd/server/main.go
  WriteTimeout: 2 * time.Minute,                // 覆盖最坏并发 cover 上传 + 轮询
  // internal/notion/client.go
  httpClient: &http.Client{Timeout: 60 * time.Second},  // 单次请求宽松上限
  ```
- **学到的规则**：
  1. **Go HTTP timeout 不是一层**——server / client / ctx 各管各的, 任一掐就断。Debug 必须分别问"是谁先掐的"。
  2. **`Server.WriteTimeout` 不取消 handler goroutine**——只关 TCP. handler 仍跑完, 副作用 (写下游 API) 仍产生。想真"截停业务"必须 handler 内主动用 `r.Context()` + `context.WithTimeout`, 并把 ctx 透到每个下游调用。
  3. **error message 把责任方写得很明确**——`Client.Timeout exceeded while awaiting headers` 一眼看出是 `http.Client.Timeout` (不是 ctx, 不是 server)。仔细读 error 形状能省一半排查时间。
  4. **文件 / 图片上传链路 timeout 必须给宽**——下游 (Notion) 内部要处理图片, 单次 POST 时间方差大。"给宽" 不是懒, 是正确的工程化选择。

---

### httptest.NewRecorder：测 handler 不起 server（2026-05-25）

Session 1-2 用 `httptest.NewServer` 测**客户端**——客户端发请求到 fake server。
Session 3 反过来：用 `httptest.NewRecorder` 测**服务端 handler**——不起 TCP listener，直接调 `handler.ServeHTTP(recorder, request)`。

```go
rr := httptest.NewRecorder()
req := httptest.NewRequest(http.MethodPost, "/webhook-album", strings.NewReader(payload))
req.Header.Set("YURI-API-KEY", "secret")

handler.ServeHTTP(rr, req)

// rr.Code = 状态码, rr.Body = 响应 body (*bytes.Buffer)
```

**Python 对照**：FastAPI 的 `TestClient(app)` 等价——都是"不开端口直接调 handler"。

**4 个关键点**：

1. **`httptest.NewRecorder` vs `httptest.NewServer`**——两端对称：
   - `NewServer`：你写 **fake 服务端**，用来测 **client** 的请求是否正确
   - `NewRecorder`：你调 **真 handler**，用来测 **server** 的响应是否正确

2. **跨包测试：`SetBaseURL` 暴露 unexported 字段**——`notion.Client.baseURL` 是小写（包内可见），`client_test.go` 同包能直接构造。跨包（`api` 测 `notion`）不行。解法：加一个 `SetBaseURL(url string)` 方法，生产不调，测试时注入 fake URL。比 `export_test.go` 好——后者**只对同包 `_test` 可见，跨包无效**。

3. **fake 双层：fanjiao fake + notion fake**——handler 测试是集成级的，一次请求穿透两个外部依赖。两个 fake httptest.Server 各自返回 canned JSON，handler 内部 service/client/builder 全走真实逻辑。这比 mock interface 的好处：**改了内部实现不用改测试**。

4. **`decodeBody` 消费 `rr.Body` 后不能再 `.String()`**——`httptest.ResponseRecorder.Body` 是 `*bytes.Buffer`，`json.NewDecoder` 读完 buffer 就空了。后续断言用解出来的 `map[string]any`，不要再 `rr.Body.String()`。

---

### 中间件独立测试：不需要真路由（2026-05-25）

```go
okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    fmt.Fprint(w, "ok")
})
mw := VerifyAPIKey("secret")
h := mw(okHandler)

rr := httptest.NewRecorder()
req := httptest.NewRequest("GET", "/anything", nil)
req.Header.Set("YURI-API-KEY", "secret")
h.ServeHTTP(rr, req)
// rr.Code == 200
```

中间件是 `func(http.Handler) http.Handler`——它不知道也不关心自己包的是什么 handler。测试时随便给一个 "到了就说 ok" 的 handler，专注验证中间件自己的逻辑（鉴权三态：有效/无效/未配置）。

**Python 对照**：FastAPI 的 `Depends()` 也能独立测（用 `app.dependency_overrides`），但粒度没这么干净——Go 的中间件是**纯函数组合**，天然可测。

---
