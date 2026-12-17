# AeroBound — 飞机边界图与总体参数设计桌面端 (Go)

面向固定翼飞机概念设计阶段的桌面端总体参数评估与边界图（约束分析图）绘制工具。该项目在原 Python/PyQt 版本（`aircraft-boundary-diagram-drawing-software`）的基础上，修正了气动与重量计算中的单位、公式与迭代缺陷，并使用 Go 与 Windows 原生 WebView2 重构为单文件桌面程序。

## 核心改进

### 1. 航空计算引擎修正与扩展 (`internal/aero`)
- **标准大气模型 (ISA 1976)**：完整实现 0–20,000 m 对流层与平流层温度、气压、密度、声速及密度比 $\sigma = \rho/\rho_0$ 计算，不再硬编码海平面密度 `1.225`。
- **重量收敛迭代修正**：
  - 将空重比 $W_e/W_0 = A \cdot W_0^C$ 移入迭代循环内部同步更新，消除原版在循环外固定初值导致的收敛失真。
  - 移除原版中的 `random.random()` 任务段系数，改用确定性 Raymer 任务剖面系数（起飞、爬升、下降着陆）及用户可调备用燃油系数。
  - 区分螺旋桨/涡桨与喷气动力，分别应用对应的 SI 制 Breguet 航程/航时公式（包含螺旋桨效率 $\eta_p$、耗油率 BSFC/TSFC 量纲换算）。
  - 补全 Raymer 表 3.1 的 6 类机型 SI 制空重回归系数（轻型单发通航、轻型双发通航、农林通用、双发涡桨、公务喷气、动力滑翔/无人机）。
- **七类约束方程与高度衰减**：
  - 统一横轴翼载荷 $W/S$（$\text{N/m}^2$）与纵轴推重比 $T/W$ 或功重比 $P/W$（$\text{W/N}$ / $\text{W/kg}$）量纲，修正原版 `x_target` 超出 `0..120` 坐标轴导致失速线不可见的问题。
  - 修正巡航约束中动压项误用起飞动压 `qtl` 的问题，加入自然吸气、涡轮增压、涡桨与涡扇发动机的高空推力/功率衰减模型。
  - 支持 7 条边界约束：失速速度、起飞滑跑距离、着陆距离、爬升率、巡航速度、实用升限、盘旋机动载荷因子。
  - 自动求解可行域多边形与最优点（最小推重比/功重比交点），实时反算起飞总重 $W_0$、机翼面积 $S$、所需功率 $P$ 或推力 $T$ 及重量分解。

### 2. 桌面端架构与交互 (`cmd/aerobound`, `internal/server`, `internal/ui`)
- **纯 Go 零 CGO 编译**：基于 `github.com/jchv/go-webview2` 与内嵌静态资源 (`embed.FS`) + 本地回环 HTTP 服务 (`127.0.0.1:0`)，无需安装 gcc 或 Python 运行环境，单文件 `AeroBound.exe` 直接运行。
- **高对比度工程界面**：采用 `@monochrome` 风格，配合 ISO 128-2 线型区分各条约束曲线与斜线可行域填充。
- **交互与分析功能**：
  - 内置 6 型真实参考机型预设（Cessna 172S、Cirrus SR22、Diamond DA42-VI、King Air 350、Citation CJ3、AT-502 级农林涡桨），支持一键加载与对比。
  - 支持国际单位制 (SI)、工程公制与英制单位实时切换。
  - 支持画布内拖动设计点实时评估机翼面积、推力/功率及各约束裕度，支持缩放平移与基准方案叠加对比。
  - 支持导出矢量 SVG、300 DPI PNG 图片、CSV 采样数据与 Markdown 计算报告。

## 目录结构

```text
.
├── cmd/aerobound/main.go        # Windows 桌面入口（DPI 感知、WebView2 窗口与生命周期管理）
├── internal/aero/
│   ├── atmosphere.go            # ISA 1976 标准大气模型
│   ├── types.go                 # 输入参数、约束曲线与求解结果数据结构
│   ├── weights.go               # 起飞总重迭代收敛与 Breguet 燃油估算
│   ├── constraints.go           # 七类约束方程、高度衰减、可行域与最优点求解
│   ├── presets.go               # 6 型真实参考机型预设
│   ├── export.go                # CSV 与 Markdown 工程报告生成
│   └── aero_test.go             # 单元测试（大气、预设收敛、导出校验）
├── internal/server/server.go    # 本地 HTTP API 与静态资源路由
├── internal/ui/
│   ├── embed.go                 # embed.FS 资源打包
│   └── assets/                  # 前端工作台界面 (index.html, styles.css, app.js)
├── AeroBound.exe                # 编译完成的 Windows x64 单文件桌面程序
├── go.mod
└── go.sum
```

## 运行与编译

### 直接运行
在 Windows 10/11（内置 Edge WebView2 运行时）上直接双击 `AeroBound.exe` 即可启动。

### 从源码编译
```powershell
$env:CGO_ENABLED="0"
go test -v ./...
go build -trimpath -ldflags="-H windowsgui -s -w" -o AeroBound.exe ./cmd/aerobound
```
