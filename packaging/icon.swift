import AppKit

// Draws the app's own icon: the power dial from its window, on a dark tile.
// usage: icon.swift <output.png> [artwork to use instead]
func rgb(_ hex: Int) -> NSColor {
    NSColor(red: CGFloat(hex >> 16 & 255) / 255, green: CGFloat(hex >> 8 & 255) / 255, blue: CGFloat(hex & 255) / 255, alpha: 1)
}
let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: 1024, pixelsHigh: 1024,
                           bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                           colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
NSGraphicsContext.current!.imageInterpolation = .high
let box = NSRect(x: 100, y: 100, width: 824, height: 824)
let mid = NSPoint(x: 512, y: 512)
NSBezierPath(roundedRect: box, xRadius: 185, yRadius: 185).addClip()

func arc(_ radius: CGFloat, _ from: CGFloat, _ to: CGFloat, _ width: CGFloat, _ color: NSColor) {
    let p = NSBezierPath()
    p.appendArc(withCenter: mid, radius: radius, startAngle: from, endAngle: to)
    p.lineWidth = width
    color.setStroke()
    p.stroke()
}

if CommandLine.arguments.count > 2 {
    NSImage(contentsOfFile: CommandLine.arguments[2])!.draw(in: box)
} else {
    NSGradient(starting: rgb(0x123D29), ending: rgb(0x0B1210))!.draw(in: box, relativeCenterPosition: .zero)
    let green = rgb(0x58E08E)
    for start in [20, 140, 260] as [CGFloat] { arc(300, start, start + 90, 34, green) }
    arc(226, 0, 360, 10, rgb(0x2C5A41))
    arc(112, 125, 415, 40, green)
    let stem = NSBezierPath()
    stem.move(to: NSPoint(x: 512, y: 520))
    stem.line(to: NSPoint(x: 512, y: 656))
    stem.lineWidth = 40
    stem.stroke()
}
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: CommandLine.arguments[1]))
