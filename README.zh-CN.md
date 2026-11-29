# flytrap

[English](README.md) | **简体中文**

用 [XGo](https://xgo.dev) 编写的技术指标与多指标共振算法库。输入 OHLCV K 线，输出逐根 K 线的共振评分、方向、指标一致度以及基于 ATR 的止损参考。

## 目录结构

```
market/     K 线数据类型与序列提取
indicator/  EMA、MACD、KDJ、BOLL、ATR、RSI、OBV、SAR
resonance/  多指标加权共振算法
examples/   可运行示例
```

## 指标

| 指标 | 函数 | 默认参数 | 说明 |
| --- | --- | --- | --- |
| EMA | `indicator.EMA` | 12 / 26 | 以前 N 个有效值的 SMA 为种子 |
| MACD | `indicator.MACD` | 12 / 26 / 9 | `HIST = 2*(DIF-DEA)`（国内常用口径） |
| KDJ | `indicator.KDJ` | 9 / 3 / 3 | K、D 使用 `SMA(X,N,1)` 平滑，`J = 3K-2D` |
| BOLL | `indicator.BOLL` | 20 / 2 | 中轨 SMA，上下轨使用总体标准差 |
| ATR | `indicator.ATR` | 14 | Wilder 平滑 |
| RSI | `indicator.RSI` | 14 | Wilder 平滑 |
| OBV | `indicator.OBV` | — | 能量潮，首根 K 线记为 0 |
| SAR | `indicator.SAR` | 0.02 / 0.2 | 抛物线转向 |

EMA、MACD、KDJ、BOLL、ATR、RSI 返回与输入等长的切片，预热期填 `math.NaN()`，方便跨指标对齐；OBV 与 SAR 从第一根 K 线起就有值。单指标函数可以独立使用，不依赖共振层。

## 安装

```sh
go get github.com/eomecon/flytrap
```

仓库已提交 XGo 生成的 Go 代码，Go 项目可以直接 import。修改 `.xgo` 源码后执行 `make gen` 重新生成。

## 快速开始

```go
package main

import (
	"fmt"

	"github.com/eomecon/flytrap/market"
	"github.com/eomecon/flytrap/resonance"
)

func main() {
	candles := loadCandles() // []market.Candle
	r, ok := resonance.Latest(candles, resonance.DefaultConfig())
	if !ok || !r.Ready {
		return
	}
	fmt.Printf("%v score=%.1f alignment=%.2f close=%.2f stop=%.2f\n",
		r.Direction, r.Score, r.Alignment, r.Close, r.StopLoss)
}
```

XGo 中可以直接运行示例：

```sh
cd examples && xgo run signal.xgo
```

输出：

```
direction=buy score=71.2 alignment=0.88 close=21.90 stop=19.50
  EMA   score=+1.00 weight=1.5
  MACD  score=+0.25 weight=1.5
  ...
```

## 共振算法

每个方向性指标先输出 `-1..1` 的分数，再按权重合成：

| 指标 | 打分规则 |
| --- | --- |
| EMA | `(EMA_fast-EMA_slow)/EMA_slow`，除以 `EMAFullSpread`（默认 2%）后截断 |
| MACD | `0.5*DIF/DEA 关系 + 0.25*DIF 零轴位置 + 0.25*柱体变化` |
| KDJ | `(K-D)/20` 截断；`K<20` 加 0.2，`K>80` 减 0.2 |
| BOLL | `(Close-Mid)/(Upper-Mid)` 截断，即收盘价在带内的相对位置 |
| RSI | `(RSI-50)/20` 截断 |
| OBV | N 周期 OBV 变化量 / 同期成交量之和，天然落在 `-1..1` |
| SAR | SAR 在收盘价下方记 +1，上方记 -1，相等记 0 |
| ATR | 不参与方向投票，用于波动过滤与止损 |

合成公式：

```
Score     = Σ(weight_i * score_i) / Σ(weight_i) * 100                  // -100..100
Alignment = 与 Score 同向的指标权重 / 总权重                           // 0..1
Direction = Buy  当 Score >= BuyThreshold  且 Alignment >= MinAlignment
          = Sell 当 Score <= SellThreshold 且 Alignment >= MinAlignment
          = Neutral 其他情况
StopLoss  = Close - ATRStopMult*ATR（Buy）
          = Close + ATRStopMult*ATR（Sell）
```

当 `MinATRPct > 0` 且 `ATR/Close*100` 低于该值时，结果标记为 `Filtered`，方向强制为 `Neutral`，用于过滤低波动行情。

### 默认参数

| 参数 | 默认值 |
| --- | --- |
| EMA | 12 / 26，满幅 2% |
| MACD | 12 / 26 / 9 |
| KDJ | 9 / 3 / 3 |
| BOLL | 20 / 2 |
| ATR | 14，止损倍数 2 |
| RSI | 14 |
| OBV | 30 |
| SAR | 0.02 / 0.2 |
| 权重 | EMA 1.5、MACD 1.5，其余各 1；设为 0 可关闭 |
| 阈值 | Buy 40 / Sell -40 |
| 最小一致度 | 0.5 |
| 最小 ATR 百分比 | 0（关闭） |

### 预热期

指标全部就绪前的结果 `Ready=false`。默认前 33 根 K 线为预热期，第 34 根开始 `Ready=true`：

```
warmup = max(max(EMAFast, EMASlow)-1,
             MACDSlow+MACDSignal-2,
             KDJPeriod-1,
             BOLLPeriod-1,
             ATRPeriod-1,
             RSIPeriod,
             OBVPeriod)
```

预热期内 `ATR` 与 `ATRPct` 置 0，`Result` 可以直接 JSON 序列化，不会出现 `NaN`。

## 自定义配置

建议从 `resonance.DefaultConfig()` 出发修改：

```go
cfg := resonance.DefaultConfig()
cfg.BuyThreshold = 55
cfg.SellThreshold = -55
cfg.MinAlignment = 0.7
cfg.MinATRPct = 0.5
cfg.Weights.KDJ = 0 // 关闭 KDJ
r, ok := resonance.Latest(candles, cfg)
```

传入零值 `resonance.Config{}` 等价于使用默认配置。部分字段的自定义配置建议从默认配置复制，避免零值语义不清。

## 开发

```sh
make gen      # xgo go ./...，重新生成 Go 代码
make test     # go test ./...
make race     # 竞态检测
make cover    # 覆盖率
make example  # 运行 examples
```

`xgo_autogen.go` 是 XGo 的生成产物，需要随源码一起提交，这样未安装 XGo 的 Go 用户也能直接使用。

## 说明

技术指标均为滞后指标，共振结果只适合作为策略过滤或研究参考，不构成投资建议。
