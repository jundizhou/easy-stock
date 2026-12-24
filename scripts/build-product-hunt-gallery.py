"""Create Product Hunt gallery assets from existing, documented screenshots."""
from pathlib import Path
import textwrap
from PIL import Image, ImageDraw, ImageFont, ImageOps

ROOT = Path(__file__).resolve().parent.parent
OUTPUT = ROOT / 'docs/product-hunt/assets'
OUTPUT.mkdir(parents=True, exist_ok=True)
FONT = '/System/Library/Fonts/Supplemental/Arial.ttf'
BOLD = '/System/Library/Fonts/Supplemental/Arial Bold.ttf'


def font(size, bold=False):
    return ImageFont.truetype(BOLD if bold else FONT, size)


scenes = [
    ('research', '01 / STOCK RESEARCH', 'A thesis.\nBoth sides.\nThe evidence.',
     'Read a company summary, a research judgment, and the risks that need another look.',
     'docs/assets/readme-stock-analysis-2026-11.webp',
     'Chinese app interface / Historical screenshot; prices and scores are not current.'),
    ('evidence', '02 / INSPECT THE REASONING', 'What supports it?\nWhat could\nweaken it?',
     'Compare supporting and opposing evidence, then follow the source references.',
     'docs/assets/easy-stock-stock-research-2026-10.jpg',
     'Chinese component preview / Fictional documentation data, not a live research report.'),
    ('portfolio', '03 / PORTFOLIO CHECKS', 'Review holdings\nas a portfolio.',
     'Look at holding logic, portfolio structure, risk management, and strategy fit together.',
     'docs/assets/readme-portfolio-inspection-2026-11.webp',
     'Chinese app interface / Historical screenshot; holdings and scores illustrate the interface.'),
]

logo = Image.open(ROOT / 'desktop/assets/easy-stock.png').convert('RGBA')
logo.resize((240, 240), Image.Resampling.LANCZOS).save(OUTPUT / 'product-hunt-thumbnail.png')
for slug, chapter, title, description, screenshot, note in scenes:
    image = Image.new('RGB', (1270, 760), '#f6f5ef')
    draw = ImageDraw.Draw(image)
    image.paste(logo.resize((32, 32), Image.Resampling.LANCZOS), (35, 27), logo.resize((32, 32), Image.Resampling.LANCZOS))
    draw.text((78, 29), 'easy-stock', fill='#202822', font=font(24, True))
    draw.text((884, 36), 'AI RESEARCH / CHINA A-SHARES', fill='#626b63', font=font(12))
    draw.line((35, 78, 1235, 78), fill='#d9ddd4')
    draw.text((35, 167), chapter, fill='#b15b3a', font=font(12, True))
    draw.multiline_text((35, 208), title, fill='#202822', font=font(37, True), spacing=10)
    text_y = 235 + len(title.splitlines()) * 47
    draw.multiline_text((35, text_y), '\n'.join(textwrap.wrap(description, width=29)), fill='#626b63', font=font(17), spacing=9)
    draw.text((35, 642), 'Windows + macOS', fill='#2a6650', font=font(13))
    draw.text((35, 666), 'Bring your model API', fill='#626b63', font=font(12))
    draw.rounded_rectangle((362, 110, 1235, 695), radius=6, fill='#fffefa', outline='#cdd5c8')
    shot = Image.open(ROOT / screenshot).convert('RGB')
    shot = ImageOps.contain(shot, (869, 581), Image.Resampling.LANCZOS)
    image.paste(shot, (364 + (869-shot.width)//2, 112 + (581-shot.height)//2))
    draw.text((35, 721), note, fill='#626b63', font=font(11))
    target = OUTPUT / f'product-hunt-{slug}.png'
    image.save(target, optimize=True)
    print(target)
