#!/usr/bin/env python3
"""Build a local example repository and its offline AST Metrics change report."""

import argparse
from datetime import datetime, timedelta, timezone
import os
from pathlib import Path
import subprocess


def write(root, name, text):
    path = root / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text.rstrip() + "\n", encoding="utf-8")


def create_shop(root):
    # Keep git commits local and make the abbreviated IDs reproducible.
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
               GIT_AUTHOR_NAME="Demo", GIT_COMMITTER_NAME="Demo",
               GIT_AUTHOR_EMAIL="demo@example.org", GIT_COMMITTER_EMAIL="demo@example.org")

    def git(*args):
        subprocess.run(["git", *args], env=env, cwd=root, check=True)

    def commit(n, message):
        date = datetime(2026, 1, 1, tzinfo=timezone.utc) + timedelta(days=n)
        env.update(GIT_AUTHOR_DATE=date.isoformat(), GIT_COMMITTER_DATE=date.isoformat())
        git("add", ".")
        git("commit", "-qm", message)

    git("init", "-q", "-b", "main", "--object-format=sha1")
    write(root, "checkout/submit.ts", """
import { create } from '../orders/create';
export const checkout = () => create();
""")
    write(root, "orders/create.ts", """
import { pay } from '../payments/pay';
export function create(){return pay();}
""")
    write(root, "warehouse/stock.ts", """
import { reserve } from '../inventory/reserve';
export const stock = () => 10;
export const allocate = reserve;
""")
    write(root, "inventory/reserve.ts", """
import { stock } from '../warehouse/stock';
export function reserve(){return stock();}
""")
    write(root, "shipping/rates.ts", """export function shippingFee(total: number, express: boolean, zone: number) {
  return total > 100 ? 0 : 6;
}

export function acceptReturn(days: number, damaged: boolean, sealed: boolean) {
  if (days < 30) {
    if (sealed) {
      if (!damaged) return true;
    }
  }
  return false;
}

export function tax(rate: number) {
  return Math.max(0, rate);
}

export function legacyFee(total: number) {
  return total > 0 ? 1 : 0;
}
""")
    # Ten edits after the root commit. The payment test accompanies eight,
    # invoice calculations seven, and refunds five.
    for n in range(11):
        write(root, "payments/pay.ts", f"export const limit = {n};\nexport function pay(){{return true;}}")
        if n not in (2, 8):
            write(root, "tests/payment.test.ts", f"export const expectedLimit = {n};")
        if n == 0 or n >= 4:
            write(root, "invoices/totals.py", f"PAYMENT_LIMIT = {n}")
        if n % 2 == 0:
            write(root, "refunds/refund.ts", f"export const refundLimit = {n};")
        commit(n, f"Set payment limit to {n}" if n else "Create shop")

    write(root, "payments/pay.ts", """import { checkout } from '../checkout/submit';

export function pay(balance = 50) {
  if (balance < 0) return false;
  return true;
}
export const retry = checkout;
export const limit = 11;
""")
    write(root, "warehouse/stock.ts", "export const stock = () => 10;")
    write(root, "receipts/confirm.ts", "import { pay } from '../payments/pay'; export const confirm = pay;")
    write(root, "shipping/rates.ts", """export function shippingFee(total: number, express: boolean, zone: number) {
  if (express) {
    if (zone > 2) {
      if (total < 50) return 20;
      return 14;
    }
    return 8;
  }
  return total > 100 ? 0 : 6;
}

export function acceptReturn(days: number, damaged: boolean, sealed: boolean) {
  return days < 30 && sealed && !damaged;
}

export function tax(rate: number) {
  if (rate < 0 || rate > 100) return 0;
  return rate;
}

export function applyCoupon(total: number, valid: boolean) {
  if (valid && total > 25) return total - 5;
  return total;
}
""")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="Local AST Metrics executable")
    parser.add_argument("output", type=Path, help="New directory for the demo")
    args = parser.parse_args()
    binary, output = args.binary.resolve(), args.output.absolute()
    if not binary.is_file():
        parser.error(f"Cannot find {binary}. Build the CLI first.")
    root = output / "shop"
    if output.exists():
        parser.error(f"{output} already exists. Choose a new directory.")
    root.mkdir(parents=True)
    create_shop(root)
    for ext in ("html", "md"):
        subprocess.run([binary, "arch", "--since", "main", "-o", output / f"changes.{ext}"],
                       cwd=root, check=True)
    print("Inspect commits in", root)
    print((output / "changes.html").as_uri())


if __name__ == "__main__":
    main()
