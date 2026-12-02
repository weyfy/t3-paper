"""Draws icon.png (512x512): a black rounded tile with "T3" and a line like a text cursor."""
import sys
from PIL import Image, ImageDraw, ImageFont

out = sys.argv[1]
S = 512
im = Image.new("RGBA", (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(im)
d.rounded_rectangle((16, 16, S - 16, S - 16), radius=96, fill="black")
font = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", 230)
box = d.textbbox((0, 0), "T3", font=font)
w, h = box[2] - box[0], box[3] - box[1]
d.text(((S - w) / 2 - box[0], 150 - box[1]), "T3", font=font, fill="white")
d.rounded_rectangle((132, 400, 380, 424), radius=12, fill="white")
im.save(out)
