package org.easystock.android.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.KLineBar
import kotlin.math.max
import kotlin.math.min

private val Ma5Color = Color(0xFFF59E0B)
private val Ma10Color = Color(0xFF3B82F6)
private val Ma20Color = Color(0xFFA855F7)

/**
 * Interactive financial candlestick chart with:
 * - Day / Week / Month period selector
 * - MA5 / MA10 / MA20 moving averages
 * - Touch tap & drag crosshair reading live OHLCV into the top readout strip
 * - Volume histogram with A-share red/green color convention
 */
@Composable
fun InteractiveKLineChart(
    bars: List<KLineBar>,
    period: String,
    loading: Boolean,
    onPeriodChange: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = LocalEasyStockColors.current
    val visible = remember(bars) { bars.takeLast(56) }
    var selectedIdx by remember(visible) { mutableStateOf<Int?>(null) }

    val ma5 = remember(bars) { computeMA(bars, 5).takeLast(visible.size) }
    val ma10 = remember(bars) { computeMA(bars, 10).takeLast(visible.size) }
    val ma20 = remember(bars) { computeMA(bars, 20).takeLast(visible.size) }

    val activeIdx = selectedIdx?.coerceIn(0, (visible.size - 1).coerceAtLeast(0))
        ?: (visible.size - 1).takeIf { it >= 0 }
    val activeBar = activeIdx?.let { visible.getOrNull(it) }

    FinanceCard(modifier = modifier) {
        Column(modifier = Modifier.padding(12.dp)) {
            // Period strip + OHLC date
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    listOf("day" to "日K", "week" to "周K", "month" to "月K").forEach { (key, label) ->
                        val active = period == key
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(if (active) c.brandSoft else Color.Transparent)
                                .clickable { onPeriodChange(key) }
                                .padding(horizontal = 10.dp, vertical = 4.dp),
                        ) {
                            Text(
                                text = label,
                                fontSize = 12.sp,
                                fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                color = if (active) c.brand else c.textSecondary,
                            )
                        }
                    }
                }
                if (activeBar != null) {
                    Text(
                        text = activeBar.time.take(10),
                        fontSize = 11.sp,
                        color = c.textMuted,
                        style = TextStyle(fontFeatureSettings = "tnum"),
                    )
                }
            }

            // Live OHLCV + MA readout
            if (activeBar != null) {
                Spacer(Modifier.height(6.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    val numStyle = TextStyle(fontSize = 11.sp, fontFeatureSettings = "tnum", fontWeight = FontWeight.Medium)
                    Text("开 ${"%.2f".format(activeBar.open)}", style = numStyle, color = c.textSecondary)
                    Text("高 ${"%.2f".format(activeBar.high)}", style = numStyle, color = c.up)
                    Text("低 ${"%.2f".format(activeBar.low)}", style = numStyle, color = c.down)
                    Text("收 ${"%.2f".format(activeBar.close)}", style = numStyle, color = c.textPrimary)
                }
                Spacer(Modifier.height(3.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    val maStyle = TextStyle(fontSize = 10.sp, fontFeatureSettings = "tnum", fontWeight = FontWeight.Medium)
                    activeIdx?.let { idx ->
                        ma5.getOrNull(idx)?.let { Text("MA5 ${"%.2f".format(it)}", style = maStyle, color = Ma5Color) }
                        ma10.getOrNull(idx)?.let { Text("MA10 ${"%.2f".format(it)}", style = maStyle, color = Ma10Color) }
                        ma20.getOrNull(idx)?.let { Text("MA20 ${"%.2f".format(it)}", style = maStyle, color = Ma20Color) }
                    }
                    Text("量 ${formatAmountCN(activeBar.volume)}", style = maStyle, color = c.textMuted)
                }
            }

            Spacer(Modifier.height(8.dp))

            when {
                loading && visible.isEmpty() -> {
                    Box(
                        modifier = Modifier.fillMaxWidth().height(210.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
                    }
                }

                visible.isEmpty() -> {
                    Box(
                        modifier = Modifier.fillMaxWidth().height(210.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text("暂无 K 线数据", fontSize = 12.sp, color = c.textMuted)
                    }
                }

                else -> {
                    val maxPrice = visible.maxOf { it.high }
                    val minPrice = visible.minOf { it.low }
                    val priceRange = max(maxPrice - minPrice, 0.01)
                    val maxVol = max(visible.maxOf { it.volume }, 1.0)

                    Box(modifier = Modifier.fillMaxWidth()) {
                        Canvas(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(218.dp)
                                .pointerInput(visible) {
                                    detectTapGestures(
                                        onTap = { offset ->
                                            val plotW = (size.width - 42.dp.toPx()).coerceAtLeast(1f)
                                            val idx = ((offset.x / plotW) * visible.size).toInt()
                                                .coerceIn(0, visible.lastIndex)
                                            selectedIdx = if (selectedIdx == idx) null else idx
                                        },
                                    )
                                }
                                .pointerInput(visible) {
                                    detectHorizontalDragGestures(
                                        onHorizontalDrag = { change, _ ->
                                            val plotW = (size.width - 42.dp.toPx()).coerceAtLeast(1f)
                                            val idx = ((change.position.x / plotW) * visible.size).toInt()
                                                .coerceIn(0, visible.lastIndex)
                                            selectedIdx = idx
                                        },
                                    )
                                },
                        ) {
                            val topPad = 6f
                            val priceBottom = size.height * 0.72f
                            val priceHeight = priceBottom - topPad
                            val volTop = size.height * 0.78f
                            val volHeight = size.height - volTop
                            val plotWidth = (size.width - 42.dp.toPx()).coerceAtLeast(1f)
                            val step = plotWidth / visible.size
                            val bodyWidth = (step * 0.64f).coerceIn(2.5f, 14f)

                            fun priceY(v: Double): Float =
                                topPad + priceHeight - (((v - minPrice) / priceRange).toFloat() * priceHeight)

                            // Crisp grid lines
                            repeat(4) { i ->
                                val y = topPad + priceHeight * (i / 3f)
                                drawLine(
                                    color = c.divider,
                                    start = Offset(0f, y),
                                    end = Offset(size.width, y),
                                    strokeWidth = 1f,
                                )
                            }
                            drawLine(
                                color = c.divider,
                                start = Offset(0f, volTop - 4f),
                                end = Offset(size.width, volTop - 4f),
                                strokeWidth = 1f,
                            )

                            // Candles & volume bars
                            visible.forEachIndexed { i, bar ->
                                val cx = i * step + step / 2f
                                val rising = bar.close >= bar.open
                                val color = if (rising) c.up else c.down

                                drawLine(
                                    color = color,
                                    start = Offset(cx, priceY(bar.high)),
                                    end = Offset(cx, priceY(bar.low)),
                                    strokeWidth = 1.8f,
                                )
                                val top = priceY(max(bar.open, bar.close))
                                val bottom = priceY(min(bar.open, bar.close))
                                drawRect(
                                    color = color,
                                    topLeft = Offset(cx - bodyWidth / 2f, top),
                                    size = Size(bodyWidth, max(bottom - top, 2f)),
                                )

                                val vh = ((bar.volume / maxVol).toFloat() * volHeight).coerceAtLeast(1.5f)
                                drawRect(
                                    color = color.copy(alpha = 0.45f),
                                    topLeft = Offset(cx - bodyWidth / 2f, size.height - vh),
                                    size = Size(bodyWidth, vh),
                                )
                            }

                            // Moving average overlays
                            fun drawMA(series: List<Double?>, color: Color) {
                                val path = Path()
                                var started = false
                                series.forEachIndexed { i, value ->
                                    if (value == null) {
                                        started = false
                                        return@forEachIndexed
                                    }
                                    val x = i * step + step / 2f
                                    val y = priceY(value).coerceIn(topPad, priceBottom)
                                    if (!started) {
                                        path.moveTo(x, y)
                                        started = true
                                    } else {
                                        path.lineTo(x, y)
                                    }
                                }
                                if (started) {
                                    drawPath(path, color = color, style = Stroke(width = 2.2f))
                                }
                            }
                            drawMA(ma5, Ma5Color)
                            drawMA(ma10, Ma10Color)
                            drawMA(ma20, Ma20Color)

                            // Touch crosshair
                            selectedIdx?.coerceIn(0, visible.lastIndex)?.let { idx ->
                                val cx = idx * step + step / 2f
                                val cy = priceY(visible[idx].close)
                                val dash = PathEffect.dashPathEffect(floatArrayOf(8f, 6f), 0f)
                                drawLine(
                                    color = c.brand.copy(alpha = 0.75f),
                                    start = Offset(cx, topPad),
                                    end = Offset(cx, size.height),
                                    strokeWidth = 1.5f,
                                    pathEffect = dash,
                                )
                                drawLine(
                                    color = c.brand.copy(alpha = 0.75f),
                                    start = Offset(0f, cy),
                                    end = Offset(size.width, cy),
                                    strokeWidth = 1.5f,
                                    pathEffect = dash,
                                )
                                drawCircle(color = c.brand, radius = 5f, center = Offset(cx, cy))
                            }
                        }

                        // Subtle right-edge price ticks
                        Column(
                            modifier = Modifier
                                .align(Alignment.TopEnd)
                                .height(158.dp)
                                .padding(end = 2.dp),
                            verticalArrangement = Arrangement.SpaceBetween,
                            horizontalAlignment = Alignment.End,
                        ) {
                            val tickStyle = TextStyle(fontSize = 9.sp, fontFeatureSettings = "tnum", color = c.textMuted)
                            Text("%.2f".format(maxPrice), style = tickStyle)
                            Text("%.2f".format((maxPrice + minPrice) / 2.0), style = tickStyle)
                            Text("%.2f".format(minPrice), style = tickStyle)
                        }
                    }

                    Text(
                        text = if (selectedIdx != null) "左右滑动查看逐日数据，点击图表取消十字线" else "点击或滑动 K 线可启用十字光标查价",
                        fontSize = 10.sp,
                        color = c.textMuted,
                        modifier = Modifier.padding(top = 4.dp),
                    )
                }
            }
        }
    }
}

private fun computeMA(bars: List<KLineBar>, window: Int): List<Double?> {
    if (bars.isEmpty()) return emptyList()
    val result = MutableList<Double?>(bars.size) { null }
    var sum = 0.0
    for (i in bars.indices) {
        sum += bars[i].close
        if (i >= window) {
            sum -= bars[i - window].close
        }
        if (i >= window - 1) {
            result[i] = sum / window
        }
    }
    return result
}
