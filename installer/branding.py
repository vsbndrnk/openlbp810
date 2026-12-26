"""Generate the OpenLBP 810 wizard illustrations and setup icon."""

import os
from pathlib import Path
import sys

from PIL import Image, ImageDraw, ImageFont


NAVY = "#09182C"
BLUE = "#4FD9F4"
WHITE = "#EAF8FF"
MUTED = "#A5C3DE"


def background(width, height):
    image = Image.new("RGB", (width, height))
    draw = ImageDraw.Draw(image)
    for y in range(height):
        blend = y / height
        draw.line((0, y, width, y), fill=(
            round(9 + 12 * blend), round(24 + 41 * blend), round(44 + 62 * blend)
        ))
    return image


def printer(draw, x, y, scale):
    def box(points):
        return tuple(round(p * scale + (x if i % 2 == 0 else y)) for i, p in enumerate(points))

    def line(points, color=BLUE, width=3):
        draw.line(box(points), fill=color, width=max(1, round(width * scale)), joint="curve")

    def round_rect(points, fill, outline, radius=8):
        draw.rounded_rectangle(box(points), radius=round(radius * scale), fill=fill,
                               outline=outline, width=max(1, round(3 * scale)))

    round_rect((12, 4, 78, 64), "#16324D", BLUE)
    round_rect((0, 40, 90, 85), "#122940", BLUE, 10)
    round_rect((16, 68, 74, 106), "#18354D", BLUE, 5)
    line((23, 80, 66, 80), MUTED, 2)
    line((23, 89, 58, 89), MUTED, 2)
    line((23, 98, 50, 98), MUTED, 2)
    draw.ellipse(box((70, 50, 77, 57)), fill=BLUE)


def font(name, size):
    folder = Path(os.environ.get("WINDIR", r"C:\Windows")) / "Fonts"
    return ImageFont.truetype(str(folder / name), size)


def build(output):
    output.mkdir(parents=True, exist_ok=True)

    panel = background(328, 628)
    draw = ImageDraw.Draw(panel)
    for x in range(24, 328, 28):
        for y in range(88, 496, 28):
            draw.ellipse((x, y, x + 2, y + 2), fill="#274561")
    draw.rounded_rectangle((51, 135, 277, 401), radius=36, fill="#10243B", outline="#345574", width=2)
    printer(draw, 88, 174, 1.68)
    draw.rectangle((30, 48, 71, 52), fill=BLUE)
    draw.text((30, 465), "OpenLBP 810", font=font("seguisb.ttf", 39), fill=WHITE)
    draw.text((31, 522), "Canon LBP-810", font=font("segoeui.ttf", 23), fill=MUTED)
    draw.line((30, 582, 298, 582), fill="#44637D", width=2)
    panel.resize((164, 314), Image.Resampling.LANCZOS).save(output / "wizard.bmp")

    icon = Image.new("RGBA", (256, 256))
    draw = ImageDraw.Draw(icon)
    draw.rounded_rectangle((8, 8, 248, 248), radius=47, fill=NAVY)
    printer(draw, 52, 40, 1.68)
    icon.save(output / "setup.ico", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])

    badge = Image.new("RGB", (110, 110), "white")
    badge.paste(icon.resize((96, 96), Image.Resampling.LANCZOS), (7, 7),
                icon.getchannel("A").resize((96, 96), Image.Resampling.LANCZOS))
    badge.resize((55, 55), Image.Resampling.LANCZOS).save(output / "wizard-small.bmp")


if __name__ == "__main__":
    build(Path(sys.argv[1]))
