#!/usr/bin/env python3
"""
List flashcards due for review today.
Usage: srm-due.py <deck.json>
"""
import sys
import json
from datetime import date


def main():
    if len(sys.argv) < 2:
        print("Usage: srm-due.py <deck.json>", file=sys.stderr)
        sys.exit(1)

    deck_file = sys.argv[1]
    today = date.today().isoformat()

    try:
        with open(deck_file) as f:
            deck = json.load(f)
    except FileNotFoundError:
        print(f"No deck found at {deck_file}.")
        print("Run /skill:track-retention in Pi chat first.")
        sys.exit(0)

    due = [c for c in deck if c.get("due_date", "0000-00-00") <= today]

    if not due:
        print(f"No cards due today ({today}).")
        upcoming = sorted(
            [c for c in deck if c.get("due_date", "9999-99-99") > today],
            key=lambda c: c.get("due_date", "9999-99-99")
        )
        if upcoming:
            print("\nUpcoming:")
            for card in upcoming[:5]:
                print(f"  [{card['id']}] {card['front'][:70]}...")
                print(f"         due {card['due_date']}")
        return

    print(f"{len(due)} card(s) due today ({today}):\n")
    for card in due:
        print(f"[{card['id']}] ({card['category']}) {card['front']}")
        print(f"     Topic: {card['topic']}")
        print(f"     Interval: {card['interval']}d  |  EF: {card['ease_factor']:.2f}  |  Reps: {card['repetitions']}")
        print()


if __name__ == "__main__":
    main()
