import asyncio, os, glob, sys
from playwright.async_api import async_playwright
D = sys.argv[1]
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(proxy={"server": os.environ.get("https_proxy", "http://127.0.0.1:43299")})
        ctx = await b.new_context(viewport={"width": 1440, "height": 900}, ignore_https_errors=True)
        pg = await ctx.new_page()
        errs = []
        pg.on("console", lambda m: errs.append(m.text) if m.type == "error" else None)
        for f in sorted(glob.glob(os.path.join(D, "*.html"))):
            if f.endswith("index.html"): continue
            await pg.goto("file://" + f, wait_until="networkidle")
            await pg.evaluate("document.fonts.ready")
            await pg.screenshot(path=f[:-5] + ".png", clip={"x": 0, "y": 0, "width": 1440, "height": 900})
        await b.close()
        print("rendered; console errors:", errs[:5])
asyncio.run(main())
