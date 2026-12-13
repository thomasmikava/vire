#!/usr/bin/env python3
"""Create disposable fixture repositories and record their initial review cards."""

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess

HERE = Path(__file__).resolve().parent


def run(root, *args, data=None, capture=False, env=None):
    command = [str(arg) for arg in args]
    return subprocess.run(command, cwd=root, input=data, text=True, check=True,
                          stdout=subprocess.PIPE if capture else None, env=env).stdout


def git(root, *args):
    return run(root, "git", *args, capture=True).strip()


def init(dst, kind, branches, vire):
    shutil.copytree(HERE / kind / "base", dst)
    git(dst, "init", "-b", "main")
    git(dst, "config", "user.name", "Vire Fixtures")
    git(dst, "config", "user.email", "fixtures@example.invalid")
    git(dst, "config", "commit.gpgsign", "false")
    git(dst, "config", "core.hooksPath", os.devnull)
    for directory in (".agents", ".claude"):
        (dst / directory).mkdir(exist_ok=True)
    run(dst, vire, "init")
    git(dst, "add", ".")
    git(dst, "commit", "-m", "Add the fixture base")
    for branch, overlay, message in branches:
        git(dst, "switch", "-c", branch, "main")
        shutil.copytree(HERE / kind / overlay, dst, dirs_exist_ok=True)
        git(dst, "add", ".")
        git(dst, "commit", "-m", message)
    git(dst, "switch", "main")


def files(hunks, *paths):
    return [hunk["id"] for hunk in hunks if hunk["path"] in paths]


def step(action, target="", title="", optional=False):
    return {key: value for key, value in {
        "action": action, "target": target, "title": title, "optional": optional
    }.items() if value}


def behavior(id, surface, title, role, trigger, before, after, hunks, scenarios):
    return {"id": id, "key": id, "kind": "behavior", "surface": surface, "title": title, "role": role,
            "trigger": trigger, "before": before, "after": after, "status": "inferred",
            "hunks": hunks, "scenarios": scenarios}


def seed_review(root, branch, vire):
    diff = run(root, vire, "diff", "--branch", branch, capture=True)
    hunks = json.loads(diff)["hunks"]
    if branch == "withdraw-requests":
        request_hunks = files(hunks, "views/details.html", "app.mjs")
        record = {
            "checks": [
                {"id": "history", "card": "withdraw-request", "scenario": "withdraw",
                 "question": "What does the member see after confirming withdrawal?"},
                {"id": "pending", "card": "withdraw-request-api", "scenario": "withdraw-api",
                 "question": "Can a booking app withdraw a pending request?"},
                {"id": "booked", "card": "withdraw-request-api", "scenario": "approved-api",
                 "question": "What happens if the request is already approved?"}
            ],
            "visualStates": [
                {"id": "history", "title": "The withdrawn request stays in history",
                 "cards": ["withdraw-request"], "shot": "withdraw#3"},
                {"id": "confirm", "title": "The member can confirm withdrawal",
                 "cards": ["withdraw-request"], "shot": "withdraw#2"}
            ],
            "scenarios": [
                {"id": "withdraw", "kind": "web", "title": "Withdraw a pending request", "route": "/requests/W-104",
                 "role": "member", "viewport": "desktop", "writes": True, "steps": [
                     step("shot", title="Open a pending request"),
                     step("click", "#withdraw", optional=True),
                     step("shot", title="Ask for confirmation"),
                     step("click", "#confirm-withdraw", optional=True),
                     step("wait", "#withdrawn-note", optional=True),
                     step("shot", title="Return to the request"),
                 ]},
                {"id": "approved", "kind": "web", "title": "Open an approved request", "route": "/requests/W-120",
                 "role": "member", "viewport": "desktop"},
                {"id": "member-mobile", "kind": "web", "title": "Request on a narrow screen",
                 "route": "/requests/W-104", "role": "member", "viewport": "mobile"},
                {"id": "restricted", "kind": "web", "title": "Request when signed out", "expectedStatuses": [403],
                 "route": "/requests/W-104", "viewport": "desktop"},
                {"id": "withdraw-api", "kind": "http", "title": "Withdraw through the API",
                 "route": "/api/requests/W-104/withdraw", "method": "POST", "role": "member", "writes": True},
                {"id": "approved-api", "kind": "http", "title": "Try to withdraw an approved request",
                 "route": "/api/requests/W-120/withdraw", "method": "POST", "role": "member", "writes": True}
            ],
            "cards": [
                behavior("withdraw-request", "request-detail", "Members can withdraw pending requests", "member",
                         "a member opens a pending workshop request", "The member could only view the request.",
                         "The member can confirm withdrawal and see Withdrawn in their history.", request_hunks, ["withdraw", "approved"]),
                behavior("withdraw-request-api", "requests-api", "Apps can withdraw a pending request", "member",
                         "an app sends a withdrawal request", "The withdrawal route was missing.",
                         "Pending requests are marked withdrawn. Approved requests are refused.", files(hunks, "app.mjs"), ["withdraw-api", "approved-api"])
            ]
        }
        record["cards"][0].update({
            "explanation": "Opening the confirmation leaves the request pending. The request changes only after the member confirms.",
            "claims": [{
                "effect": "Choosing Keep request leaves the member in line.",
                "text": "Keep request closes the dialog without sending a withdrawal. The member can still withdraw later.",
                "status": "inferred"
            }]
        })
    elif branch == "room-access":
        record = {
            "checks": [{"id": "entrance", "card": "step-free-entrance", "scenario": "rooms",
                        "question": "Can a visitor find the step-free entrance on the room page?"}],
            "visualStates": [{"id": "entrance", "title": "Step-free directions",
                              "cards": ["step-free-entrance"], "shot": "rooms#1"}],
            "scenarios": [{"id": "rooms", "kind": "web", "title": "Find the step-free entrance",
                           "route": "/rooms", "viewport": "desktop"}],
            "cards": [behavior("step-free-entrance", "venues", "Room page shows the step-free entrance", "member",
                               "a member opens the workshop rooms page", "The page only showed general directions.",
                               "The page points to the step-free entrance by the courtyard.", files(hunks, "views/rooms.html"), ["rooms"])]
        }
    else:
        record = {
            "checks": [{"id": "remaining", "card": "available-seats", "scenario": "capacity",
                        "question": "How many seats does the app report as open in Meadow?"}],
            "scenarios": [{"id": "capacity", "kind": "http", "title": "Read the number of open seats",
                           "route": "/capacity/meadow", "method": "GET"}],
            "cards": [behavior("available-seats", "capacity", "Capacity response includes available seats",
                               "booking app", "the booking app reads Meadow capacity", "The response included the booked count.",
                               "The response also includes the seats still available.", files(hunks, "service.mjs"), ["capacity"])]
        }
    for position, card in enumerate(record["cards"], 1):
        card["priority"] = position
    run(root, vire, "record", "--branch", branch, data=json.dumps(record), capture=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("destination", type=lambda p: Path(p).resolve())
    parser.add_argument("--vire", type=lambda p: Path(p).resolve(),
                        default=(HERE.parent / "bin/vire").resolve())
    parser.add_argument("--no-author", action="store_true", help="Leave reviews empty for diff-only tests")
    args = parser.parse_args()
    args.destination.mkdir(parents=True, exist_ok=True)
    web = args.destination / "web"
    api = args.destination / "api"
    init(web, "web", [
        ("withdraw-requests", "withdraw", "Allow members to withdraw pending workshop requests\n\nTicket: tickets/VIRE-12.md"),
        ("room-access", "room", "Add workshop room access directions\n\nTicket: tickets/VIRE-18.md")
    ], args.vire)
    init(api, "api", [
        ("available-seats", "capacity", "Include available seats in capacity response\n\nTicket: tickets/VIRE-22.md")
    ], args.vire)
    if not args.no_author:
        for branch in ("withdraw-requests", "room-access"):
            seed_review(web, branch, args.vire)
        seed_review(api, "available-seats", args.vire)
    print(f"Web fixture: {web}\nAPI fixture: {api}")


if __name__ == "__main__":
    main()
