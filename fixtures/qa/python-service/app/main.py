from fastapi import FastAPI, HTTPException

from app.pricing import price

app = FastAPI(title="Pricing service", version="1.0.0")


@app.get("/healthz")
def healthz() -> dict[str, str]:
    return {"status": "ok"}


@app.get("/price/{tier}")
def get_price(tier: str, cents: int) -> dict[str, int | str]:
    try:
        return {"tier": tier, "cents": cents, "price": price(tier, cents)}
    except ValueError as err:
        raise HTTPException(status_code=422, detail=str(err)) from err
