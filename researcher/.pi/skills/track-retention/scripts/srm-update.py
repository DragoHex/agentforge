#!/usr/bin/env python3
"""
Update a flashcard's SM-2 scheduling after a review session.
Usage: srm-update.py <deck.json> <card_id> <quality 0-5>

Quality scale:
  5 — Perfect recall, no hesitation
  4 — Correct after brief hesitation
  3 — Correct but required significant effort
  2 — Wrong, but the answer felt familiar when shown
  1 — Wrong, hard to recall even after seeing the answer
  0 — Complete blackout
"""
import sys
import json
import math
from datetime import date, timedelta


def sm2_update(card: dict, quality: int) -> dict:
    q = max(0, min(5, quality))
    ef = card["ease_factor"]
    reps = card["repetitions"]
    interval = card["interval"]

    if q >= 3:
        if reps == 0:
            interval = 1
        elif reps == 1:
            interval = 6
        else:
            interval = math.ceil(interval * ef)
        reps += 1
    else:
        # Failed recall: restart from interval=1
        reps = 0
        interval = 1

    # SM-2 ease factor update
    ef = ef + (0.1 - (5 - q) * (0.08 + (5 - q) * 0.02))
    ef = max(1.3, ef)

    today = date.today()
    card["interval"] = interval
    card["repetitions"] = reps
    card["ease_factor"] = round(ef, 4)
    card["due_date"] = (today + timedelta(days=interval)).isoformat()
    card["last_reviewed"] = today.isoformat()
    return card


def main():
    if len(sys.argv) < 4:
        print("Usage: srm-update.py <deck.json> <card_id> <quality 0-5>", file=sys.stderr)
        sys.exit(1)

    deck_file = sys.argv[1]
    card_id = sys.argv[2]
    try:
        quality = int(sys.argv[3])
        if not 0 <= quality <= 5:
            raise ValueError
    except ValueError:
        print("Quality must be an integer between 0 and 5.", file=sys.stderr)
        sys.exit(1)

    with open(deck_file) as f:
        deck = json.load(f)

    card = next((c for c in deck if c["id"] == card_id), None)
    if card is None:
        print(f"Card '{card_id}' not found in deck.", file=sys.stderr)
        available = [c["id"] for c in deck[:10]]
        print(f"Available IDs (first 10): {available}", file=sys.stderr)
        sys.exit(1)

    updated = sm2_update(card, quality)

    with open(deck_file, "w") as f:
        json.dump(deck, f, indent=2)

    print(f"Card {card_id} updated:")
    print(f"  Quality:     {quality}/5")
    print(f"  Next review: {updated['due_date']} (in {updated['interval']} day(s))")
    print(f"  Ease factor: {updated['ease_factor']:.4f}")
    print(f"  Repetitions: {updated['repetitions']}")


if __name__ == "__main__":
    main()
