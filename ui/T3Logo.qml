import QtQuick

// T3's wordmark, drawn from the same path as T3 Code's web UI (apps/web/src/components/T3Wordmark.tsx).
// Painted once at whole-pixel size; the canvas fills with soft edges, so every pixel is then set to full ink
// or clear (half covered or more: ink). Pure black edges on e-ink, no grey fringe.
Canvas {
    id: logo
    property color ink: Theme.ink
    readonly property real ratio: 94.3941 / 56.96
    width: Math.round(height * ratio)
    antialiasing: false
    smooth: false // a fractional position must not blur the texture: sample whole pixels
    renderStrategy: Canvas.Immediate
    onInkChanged: requestPaint()
    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()
    onPaint: {
        const ctx = getContext("2d")
        ctx.reset()
        ctx.clearRect(0, 0, width, height)
        ctx.save()
        ctx.scale(width / 94.3941, height / 56.96)
        ctx.translate(-15.5309, -37)
        ctx.path = "M33.4509 93V47.56H15.5309V37H64.3309V47.56H46.4109V93H33.4509ZM86.7253 93.96C82.832 93.96 78.9653 93.4533 75.1253 92.44C71.2853 91.3733 68.032 89.88 65.3653 87.96L70.4053 78.04C72.5386 79.5867 75.0186 80.8133 77.8453 81.72C80.672 82.6267 83.5253 83.08 86.4053 83.08C89.6586 83.08 92.2186 82.44 94.0853 81.16C95.952 79.88 96.8853 78.12 96.8853 75.88C96.8853 73.7467 96.0586 72.0667 94.4053 70.84C92.752 69.6133 90.0853 69 86.4053 69H80.4853V60.44L96.0853 42.76L97.5253 47.4H68.1653V37H107.365V45.4L91.8453 63.08L85.2853 59.32H89.0453C95.9253 59.32 101.125 60.8667 104.645 63.96C108.165 67.0533 109.925 71.0267 109.925 75.88C109.925 79.0267 109.099 81.9867 107.445 84.76C105.792 87.48 103.259 89.6933 99.8453 91.4C96.432 93.1067 92.0586 93.96 86.7253 93.96Z"
        ctx.fillStyle = Theme.ink
        ctx.fill()
        ctx.restore()
        const w = Math.round(width), h = Math.round(height)
        if (w < 1 || h < 1) return
        const img = ctx.getImageData(0, 0, w, h)
        const d = img.data
        for (let i = 0; i < d.length; i += 4) {
            const on = d[i + 3] >= 128
            d[i] = on ? Math.round(ink.r * 255) : 0
            d[i + 1] = on ? Math.round(ink.g * 255) : 0
            d[i + 2] = on ? Math.round(ink.b * 255) : 0
            d[i + 3] = on ? 255 : 0
        }
        ctx.putImageData(img, 0, 0)
    }
}
