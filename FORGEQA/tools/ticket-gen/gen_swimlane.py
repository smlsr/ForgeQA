"""gen_swimlane.py — FORGEQA/plan/CURSOR_SWIMLANE.pdf (+ page-1 PNG) from plan/schedule.json.

Page 1   Agent swimlane: 12 agent windows (3 people × 4) × working days; one bar per ticket;
         gates as vertical lines; ◆ critical path; dashed = borrowed from another lane.
Page 2   Serial vs parallel: the critical chain, the blocking gates, the fan-out batches.
Page 3+  Step-by-step runbook table (when X merges → start these, on these agents).
Last     Per-person agent sequences + gate checks.
"""
import json, os, math, subprocess, collections
from reportlab.lib.pagesizes import landscape, A3
from reportlab.pdfgen import canvas
from reportlab.lib.colors import HexColor, white
from reportlab.lib.units import mm
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont

FD = "/usr/share/fonts/truetype/dejavu/"
pdfmetrics.registerFont(TTFont("DV", FD + "DejaVuSansCondensed.ttf"))
pdfmetrics.registerFont(TTFont("DVB", FD + "DejaVuSansCondensed-Bold.ttf"))
pdfmetrics.registerFont(TTFont("DVI", FD + "DejaVuSansCondensed-Oblique.ttf"))

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
S = json.load(open(os.path.join(ROOT, "plan", "schedule.json")))
TK = {t["id"]: t for t in S["tickets"]}
PEOPLE = S["people"]; PER = S["agentsPerPerson"]; MS = S["makespanDays"]

INK, PAPER, TEAL, GROUND, LINE, MUTED = "#182A2E", "#F7FAFA", "#0B6E6E", "#0E1719", "#D5DEDE", "#5C6F72"
GC = {"platform": "#6B7A7D", "api": "#0B6E6E", "worker": "#0E1719", "skills": "#B8641E", "voice": "#B0326A",
      "connectors": "#3F7F3A", "console": "#9C7A12", "install": "#1F4E79", "quality": "#7A2D2D"}
GN = {"platform": "Platform + ports", "api": "API", "worker": "Worker / stages", "skills": "Skills", "voice": "Voice",
      "connectors": "Connectors", "console": "Console UI", "install": "Install / CLI", "quality": "Forge + E2E + quality"}

W, H = landscape(A3)
OUT = os.path.join(ROOT, "plan", "CURSOR_SWIMLANE.pdf")
c = canvas.Canvas(OUT, pagesize=(W, H))
c.setTitle("FORGE-QA Cursor swimlane")
page = [0]


def wrapw(text, font, size, width):
    words = text.split(" "); lines = []; cur = ""
    for w in words:
        t = (cur + " " + w).strip()
        if pdfmetrics.stringWidth(t, font, size) <= width or not cur: cur = t
        else: lines.append(cur); cur = w
    if cur: lines.append(cur)
    return lines


def header(title, sub):
    page[0] += 1
    c.setFillColor(HexColor(PAPER)); c.rect(0, 0, W, H, stroke=0, fill=1)
    c.setFillColor(HexColor(INK)); c.setFont("DVB", 17); c.drawString(14 * mm, H - 15 * mm, title)
    c.setFont("DV", 8.5); c.setFillColor(HexColor(MUTED))
    for k, s in enumerate(wrapw(sub, "DV", 8.5, W - 28 * mm)[:2]): c.drawString(14 * mm, H - 20.5 * mm - k * 3.8 * mm, s)


def footer():
    c.setFont("DV", 7); c.setFillColor(HexColor(MUTED))
    c.drawString(14 * mm, 7 * mm, "FORGEQA/plan/CURSOR_SWIMLANE.pdf · generated from FORGEQA/plan/schedule.json by FORGEQA/tools/ticket-gen/gen_swimlane.py · "
                 "runbook: FORGEQA/plan/BUILD_PLAN.md · live helper: FORGEQA/tools/ticket-gen/next.py")
    c.drawRightString(W - 14 * mm, 7 * mm, f"page {page[0]}")


NA = len(PEOPLE) * PER
WIN = S["mergeWindows"]; HD = S["hoursPerDay"]


def short_label(lbl):      # 'Day 3 13:00' -> 'D3 13:00'
    return lbl.replace("Day ", "D")


EVT_LABEL = {round(e["t"], 6): e["label"] for e in S["events"]}


# ======================= page 1: agent swimlane =======================
header(f"FORGE-QA — Cursor Cloud Agent swimlane ({len(PEOPLE)} people × {PER} agent windows · merges at {', '.join(WIN)})",
       f"{len(TK)} tickets · {S['agentHours']:g} agent-hours · last merge {S['makespanLabel']} ({S['workdays']} working days) · each bar = one Cloud Agent on one branch: "
       "solid = agent working until the PR is green, pale tail = PR waiting for the next merge window. Bars start only at merge windows (thin lines). "
       "◆ = critical path · dashed outline = borrowed from another person's lane · red lines = gates.")
left = 14 * mm; lab = 30 * mm; top = H - 42 * mm; bottom = 22 * mm
days = int(S["workdays"])
gx0 = left + lab; gw = W - 14 * mm - gx0; dw = gw / days
rows = [(p, k) for p in PEOPLE for k in range(1, PER + 1)]
rh = (top - bottom) / (len(rows) + 0.6 * (len(PEOPLE) - 1))
# day header
c.setFont("DVB", 7.5); c.setFillColor(HexColor(TEAL))
for dd in range(days):
    x = gx0 + dd * dw
    c.drawCentredString(x + dw / 2, top + 2 * mm, f"Day {dd + 1}")
    c.setStrokeColor(HexColor(LINE)); c.setLineWidth(0.4); c.line(x, top, x, bottom)
    c.setDash(1, 2)
    for wl in WIN[:-1]:                      # intra-day merge windows (the day-end one is the next day's left edge)
        hh, mi = map(int, wl.split(":")); fx = ((hh - 8) + mi / 60) / HD
        c.line(x + fx * dw, top, x + fx * dw, bottom)
        if dd == 0:
            c.setFont("DV", 5.5); c.setFillColor(HexColor(MUTED)); c.drawCentredString(x + fx * dw, top + 0.6 * mm, wl)
            c.setFont("DVB", 7.5); c.setFillColor(HexColor(TEAL))
    c.setDash()
c.line(gx0 + days * dw, top, gx0 + days * dw, bottom)
y = top; rowy = {}
for pi, p in enumerate(PEOPLE):
    if pi: y -= 0.6 * rh
    lanes = sorted({g for g, o in S["homeLanes"].items() if o == p}, key=list(GC).index)
    for k in range(1, PER + 1):
        y -= rh; rowy[(p, k)] = y
        c.setFillColor(HexColor("#EAF1F1" if k % 2 else PAPER)); c.rect(left, y, W - 28 * mm, rh, stroke=0, fill=1)
        c.setFillColor(HexColor(INK)); c.setFont("DVB", 8)
        c.drawString(left + 1 * mm, y + rh / 2 - 1 * mm, f"{p} · agent {k}")
    c.setFont("DV", 6.2); c.setFillColor(HexColor(MUTED))
    c.drawString(left + 1 * mm, rowy[(p, PER)] - 3 * mm, "home: " + ", ".join(GN[g] for g in lanes)[:60])
# bars
for t in S["tickets"]:
    y0 = rowy[(t["owner"], t["slot"])]
    x = gx0 + t["start"] * dw + 0.4 * mm; bw = (t["end"] - t["start"]) * dw - 0.8 * mm
    col = HexColor(GC[t["group"]])
    rx = gx0 + t["ready"] * dw                  # PR green; pale tail until the merge window
    c.saveState(); c.setFillColor(col); c.setFillAlpha(0.28)
    c.roundRect(x, y0 + 0.8 * mm, bw, rh - 1.6 * mm, 1.2 * mm, stroke=0, fill=1); c.restoreState()
    c.setFillColor(col)
    c.roundRect(x, y0 + 0.8 * mm, max(rx - x - 0.4 * mm, 1 * mm), rh - 1.6 * mm, 1.2 * mm, stroke=0, fill=1)
    if t["borrowed"]:
        c.setStrokeColor(HexColor("#E0B400")); c.setLineWidth(1.1); c.setDash(2, 1.2)
        c.roundRect(x, y0 + 0.8 * mm, bw, rh - 1.6 * mm, 1.2 * mm, stroke=1, fill=0); c.setDash()
    if t["critical"]:
        c.setStrokeColor(HexColor("#E4572E")); c.setLineWidth(1.4)
        c.roundRect(x, y0 + 0.8 * mm, bw, rh - 1.6 * mm, 1.2 * mm, stroke=1, fill=0)
    c.setFillColor(white)
    label = ("◆" if t["critical"] else "") + t["id"]
    fs = 7.2
    while pdfmetrics.stringWidth(label, "DVB", fs) > bw - 1.2 * mm and fs > 4.8: fs -= 0.3
    c.setFont("DVB", fs); c.drawString(x + 0.8 * mm, y0 + rh - 1.6 * mm - fs * 0.9, label)
    sub = t["summary"]
    lines = wrapw(sub, "DV", 5, max(rx - x - 1.8 * mm, 4 * mm))
    c.setFont("DV", 5)
    room = int((rh - 3.2 * mm - fs) / 5.6)
    for k2, s in enumerate(lines[:max(room, 0)]):
        if k2 == room - 1 and len(lines) > room: s = s[:max(len(s) - 1, 1)] + "…"
        c.drawString(x + 0.8 * mm, y0 + rh - 2.4 * mm - fs - k2 * 5.6, s)
# gates (labels stacked in rows above the day header so close gates never overlap)
rows_end = []
for gt in sorted(S["gates"], key=lambda g: g["reachedDay"]):
    x = gx0 + gt["reachedDay"] * dw
    lbl = f"{gt['key']} " + {"G0": "Skeleton", "G1": "Contracts", "G2": "Platform", "G3": "API", "G4": "Phase A/B",
                              "G5": "Phase C", "G6": "Voice", "G7": "Console", "G8": "Release"}.get(gt["key"], gt["name"])
    lw = pdfmetrics.stringWidth(lbl, "DVB", 7)
    r = next((k for k, e in enumerate(rows_end) if x - lw > e + 2 * mm), len(rows_end))
    if r == len(rows_end): rows_end.append(0)
    rows_end[r] = x
    ly_ = top + 6.5 * mm + r * 3.6 * mm
    c.setStrokeColor(HexColor("#C0392B")); c.setLineWidth(1.3 if gt["blocking"] else 0.8)
    if not gt["blocking"]: c.setDash(3, 2)
    c.line(x, ly_ - 0.8 * mm, x, bottom); c.setDash()
    c.setFillColor(HexColor("#C0392B")); c.setFont("DVB", 7)
    c.drawRightString(x - 0.8 * mm, ly_, lbl)
# legend
ly = 12 * mm; lx = left
c.setFont("DV", 7)
for g in GC:
    c.setFillColor(HexColor(GC[g])); c.rect(lx, ly, 4 * mm, 3 * mm, stroke=0, fill=1)
    c.setFillColor(HexColor(INK)); c.drawString(lx + 5 * mm, ly + 0.5 * mm, GN[g]); lx += 8 * mm + pdfmetrics.stringWidth(GN[g], "DV", 7)
c.setStrokeColor(HexColor("#E4572E")); c.setLineWidth(1.4); c.rect(lx, ly, 4 * mm, 3 * mm, stroke=1, fill=0)
c.setFillColor(HexColor(INK)); c.drawString(lx + 5 * mm, ly + 0.5 * mm, "◆ critical path"); lx += 28 * mm
c.setStrokeColor(HexColor("#E0B400")); c.setDash(2, 1.2); c.rect(lx, ly, 4 * mm, 3 * mm, stroke=1, fill=0); c.setDash()
c.drawString(lx + 5 * mm, ly + 0.5 * mm, "borrowed window"); lx += 30 * mm
c.setStrokeColor(HexColor("#C0392B")); c.line(lx, ly + 1.5 * mm, lx + 6 * mm, ly + 1.5 * mm)
c.drawString(lx + 7 * mm, ly + 0.5 * mm, "gate (solid = blocking G0/G1)")
footer(); c.showPage()

# ======================= page 2: serial vs parallel =======================
header("What is serial, what gates, what batches",
       "Only the critical chain is truly serial; everything else fans out as soon as its blockers merge. G0 and G1 are the only full stops — "
       f"after G1 (ports + fakes) up to {NA} agents run at once. Every start and every merge happens at a merge window ({', '.join(WIN)}).")
y = H - 34 * mm
c.setFont("DVB", 11); c.setFillColor(HexColor(INK)); c.drawString(14 * mm, y, "1 · The serial spine (critical path — never let these wait for an agent window)"); y -= 9 * mm
cp = S["criticalPath"]; bxw = (W - 28 * mm - (len(cp) - 1) * 6 * mm) / len(cp)
for k, i in enumerate(cp):
    t = TK[i]; x = 14 * mm + k * (bxw + 6 * mm)
    c.setFillColor(HexColor(GC[t["group"]])); c.roundRect(x, y - 16 * mm, bxw, 18 * mm, 1.5 * mm, stroke=0, fill=1)
    c.setFillColor(white); c.setFont("DVB", 9); c.drawString(x + 2 * mm, y - 3 * mm, f"{i} · {t['size']}")
    c.setFont("DV", 6.3)
    for k2, s in enumerate(wrapw(t["summary"], "DV", 6.3, bxw - 4 * mm)[:3]): c.drawString(x + 2 * mm, y - 7 * mm - k2 * 2.6 * mm, s)
    c.setFont("DV", 6); c.drawString(x + 2 * mm, y - 15 * mm, f"{short_label(t['startLabel'])} → {t['owner']} a{t['slot']}")
    if k < len(cp) - 1:
        c.setFillColor(HexColor(INK)); c.setFont("DVB", 12); c.drawCentredString(x + bxw + 3 * mm, y - 8 * mm, "→")
y -= 26 * mm
c.setFont("DVB", 11); c.setFillColor(HexColor(INK)); c.drawString(14 * mm, y, "2 · Gates"); y -= 6 * mm
for gt in S["gates"]:
    c.setFont("DVB", 8); c.setFillColor(HexColor("#C0392B" if gt["blocking"] else TEAL))
    c.drawString(14 * mm, y, f"{gt['key']} {gt['name']}")
    c.setFont("DV", 7.4); c.setFillColor(HexColor(INK))
    tx = f"{'BLOCKING — ' if gt['blocking'] else 'lane-only — '}complete at {gt['reachedLabel']} · {len(gt['members'])} tickets · run: " + "; ".join(gt["checks"])
    ls = wrapw(tx, "DV", 7.4, W - 90 * mm)
    for k, s in enumerate(ls[:3]): c.drawString(76 * mm, y - k * 3.3 * mm, s)
    y -= max(len(ls[:3]), 1) * 3.3 * mm + 2.2 * mm
y -= 3 * mm
c.setFont("DVB", 11); c.drawString(14 * mm, y, "3 · Batches (a batch = everything a merge releases; start them all in separate agent windows)"); y -= 6 * mm
for e in S["events"]:
    if len(e["starts"]) < 3: continue
    c.setFont("DVB", 7.6); c.setFillColor(HexColor(TEAL))
    trig = ("kick-off" if not e["merged"] else "after " + ", ".join(e["merged"]))
    c.drawString(14 * mm, y, f"{short_label(e['label'])} · {len(e['starts'])} parallel")
    c.setFont("DV", 7.2); c.setFillColor(HexColor(INK))
    tx = trig + "  ⇒  " + "  ∥  ".join(f"{i}→{TK[i]['owner'].replace('Dev ', 'D')}a{TK[i]['slot']}" for i in e["starts"])
    ls = wrapw(tx, "DV", 7.2, W - 60 * mm)
    for k, s in enumerate(ls): c.drawString(46 * mm, y - k * 3.2 * mm, s)
    y -= len(ls) * 3.2 * mm + 1.6 * mm
    if y < 16 * mm: break
footer(); c.showPage()

# ======================= page 3+: runbook table =======================
rows = []
for n, e in enumerate(S["events"], 1):
    when = "Kick-off" if not e["merged"] else "merge " + ", ".join(e["merged"])
    gates = [g["key"] for g in S["gates"] if abs(g["reachedDay"] - e["t"]) < 1e-9]
    starts = "  ".join(f"{i}→{TK[i]['owner']} a{TK[i]['slot']}{'*' if TK[i]['borrowed'] else ''}{' ◆' if TK[i]['critical'] else ''}" for i in e["starts"]) or "— (no new work unblocked)"
    rows.append((f"{n}", short_label(e["label"]), when, " ".join(gates), starts))
per_page = None
i0 = 0
while i0 < len(rows):
    header("Step-by-step — one row per merge window: merge these, run the gate, start these",
           "Read top to bottom. If PRs land early or late, follow the rule not the clock (a ticket starts at the first window after all its blockers merge), or run next.py. "
           "* = borrowed agent window · ◆ = critical path · gate column = run that gate's checks now (page 2).")
    y = H - 33 * mm
    cols = [(14, "#"), (22, "Window"), (40, "Merge in this window"), (130, "Gate"), (146, "Then start in new agent windows (ticket → person agent#)")]
    c.setFont("DVB", 8); c.setFillColor(HexColor(TEAL))
    for x, tx in cols: c.drawString(x * mm, y, tx)
    y -= 2.5 * mm; c.setStrokeColor(HexColor(TEAL)); c.line(14 * mm, y, W - 14 * mm, y); y -= 4 * mm
    while i0 < len(rows):
        n, dl, when, gates, starts = rows[i0]
        wl = wrapw(when, "DV", 7.2, 88 * mm); sl = wrapw(starts, "DV", 7.2, W - 160 * mm)
        hh = max(len(wl), len(sl)) * 3.3 * mm + 2.4 * mm
        if y - hh < 14 * mm: break
        c.setFont("DVB", 7.2); c.setFillColor(HexColor(INK)); c.drawString(14 * mm, y, n); c.drawString(22 * mm, y, dl)
        c.setFont("DV", 7.2)
        for k, s in enumerate(wl): c.drawString(40 * mm, y - k * 3.3 * mm, s)
        c.setFont("DVB", 7.2); c.setFillColor(HexColor("#C0392B")); c.drawString(130 * mm, y, gates)
        c.setFont("DV", 7.2); c.setFillColor(HexColor(INK))
        for k, s in enumerate(sl): c.drawString(146 * mm, y - k * 3.3 * mm, s)
        y -= hh; c.setStrokeColor(HexColor(LINE)); c.setLineWidth(0.3); c.line(14 * mm, y + 3.0 * mm, W - 14 * mm, y + 3.0 * mm)
        i0 += 1
    footer(); c.showPage()

# ======================= last: per person =======================
header("Per person — your 4 agent windows in order", "Each line is one agent window over the whole build. Start the next ticket in that window when its blockers are merged "
       "(it may be later than the previous one finishing). * = borrowed from another lane.")
y = H - 34 * mm
for p in PEOPLE:
    mine = [t for t in S["tickets"] if t["owner"] == p]
    c.setFont("DVB", 11); c.setFillColor(HexColor(INK))
    c.drawString(14 * mm, y, f"{p} — {len(mine)} tickets, {sum(t['end'] - t['start'] for t in mine):g} agent-days")
    y -= 6 * mm
    for k in range(1, PER + 1):
        seq = sorted([t for t in mine if t["slot"] == k], key=lambda t: t["start"])
        tx = "  →  ".join(f"{t['id']}{'*' if t['borrowed'] else ''} ({short_label(t['startLabel'])})" for t in seq)
        c.setFont("DVB", 8); c.setFillColor(HexColor(TEAL)); c.drawString(18 * mm, y, f"agent {k}")
        c.setFont("DV", 7.6); c.setFillColor(HexColor(INK))
        ls = wrapw(tx, "DV", 7.6, W - 50 * mm)
        for k2, s in enumerate(ls): c.drawString(34 * mm, y - k2 * 3.4 * mm, s)
        y -= len(ls) * 3.4 * mm + 2 * mm
    y -= 4 * mm
footer(); c.save()

png = os.path.join(ROOT, "plan", "CURSOR_SWIMLANE-page1")
subprocess.run(["pdftoppm", "-png", "-r", "110", "-f", "1", "-l", "1", "-singlefile", OUT, png], check=True)
print("wrote", OUT, "pages", page[0], "and", png + ".png")
