"""Offline generator of Placidus reference cusps (ARCH §12.5 Q4-d п. 2).

Swiss Ephemeris is used only here, on a developer machine, to prepare test
fixtures; it is never a dependency of the backend. Run manually:

    python3 -m venv /tmp/swe && /tmp/swe/bin/pip install pyswisseph
    /tmp/swe/bin/python -I gen_swisseph.py > swisseph_placidus.csv

Inputs are the same quantities the Go code takes (RAMC, true obliquity,
geographic latitude), so the comparison checks the house mathematics alone,
independent of time scales and the ephemeris.
"""
import random
import sys

import swisseph as swe

LATS = [-66.0, -60.0, -45.0, -33.87, -10.0, 0.0, 10.0, 23.44, 40.71,
        51.48, 55.75, 59.94, 64.0, 66.0]
EPS = [23.4392911, 23.4523, 23.4361]

w = sys.stdout
w.write("ramc,eps,lat," + ",".join(f"c{i}" for i in range(1, 13)) + ",asc,mc\n")


def row(ramc, eps, lat):
    cusps, ascmc = swe.houses_armc(ramc, lat, eps, b"P")
    vals = [ramc, eps, lat, *cusps, ascmc[0], ascmc[1]]
    w.write(",".join(f"{v:.10f}" for v in vals) + "\n")


for i, lat in enumerate(LATS):
    for k in range(24):
        row(k * 15.0 + 7.5 * (i % 2), EPS[(i + k) % 3], lat)

rnd = random.Random(20261201)
for _ in range(200):
    row(rnd.uniform(0, 360), rnd.uniform(23.43, 23.46), rnd.uniform(-66.4, 66.4))
