package foundation

import "math"

// PriceAtLimit 按带符号的整数百分比计算涨跌停价，四舍五入到分。
func PriceAtLimit(previousClose float64, changePercent int) float64 {
	// 直接乘 110、90 等整数得到分，保留前收价可能带有的厘。
	// 半分处的乘积可能偏低一个浮点间隔（如 1.15 × 110），
	// 只向上移动一格，避免先按固定精度舍入而把略低于半分的值进位。
	cents := previousClose * float64(100+changePercent)
	return math.Round(math.Nextafter(cents, math.Inf(1))) / 100
}
