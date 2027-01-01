import AppKit

// Draws a plain original icon: a white N on a blue rounded square.
let size = 1024
let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size,
                           bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                           colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
let box = NSBezierPath(roundedRect: NSRect(x: 100, y: 100, width: 824, height: 824), xRadius: 185, yRadius: 185)
NSGradient(starting: NSColor(red: 0.36, green: 0.56, blue: 0.98, alpha: 1),
           ending: NSColor(red: 0.14, green: 0.24, blue: 0.70, alpha: 1))!.draw(in: box, angle: -90)
let m = NSAttributedString(string: "N", attributes: [
    .font: NSFont.systemFont(ofSize: 540, weight: .heavy), .foregroundColor: NSColor.white,
])
let s = m.size()
m.draw(at: NSPoint(x: (1024 - s.width) / 2, y: (1024 - s.height) / 2))
try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: CommandLine.arguments[1]))
