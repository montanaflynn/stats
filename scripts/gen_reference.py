"""Write the expected outputs that reference_test.go checks.

Run from the repository root:

    uv run --with numpy --with scipy --with mpmath python -I scripts/gen_reference.py

It writes one JSON file per source file to testdata/reference/. Each row has
the function's arguments, the expected result or error, and the reference used:

  exact     exact rational arithmetic (fractions), rounded once to float64
  mpmath    mpmath at 60 significant digits, rounded once to float64
  numpy..., scipy...
            the named numpy or scipy function, for non-finite inputs and for
            results that are exact in float64 anyway
  convention
            our documented behavior where it differs from numpy/scipy on
            purpose; the row's note says why

When numpy/scipy give a different value from an exact or mpmath reference, the
row keeps scipy's value under "scipy" so the data shows where scipy is
imprecise or overflows. Floats are JSON numbers, or the strings "NaN", "+Inf"
and "-Inf".
"""

import decimal
import json
import math
import os
import re
import sys
import warnings
from collections import Counter
from fractions import Fraction

import mpmath
import numpy as np
import scipy
import scipy.special as sp
import scipy.stats as st
from scipy.spatial import distance

mpmath.mp.dps = 60
warnings.simplefilter("ignore")
np.seterr(all="ignore")

INF = math.inf
NAN = math.nan
MAX = sys.float_info.max
TINY = 5e-324
MIN_NORMAL = 2.2250738585072014e-308
MAXINT = 2**63 - 1

OUT = os.path.join("testdata", "reference")


# ---------------------------------------------------------------------------
# Results


class Val:
    """An expected value from a reference implementation.

    abs and rel, if set, are absolute and relative tolerance floors for this
    row, for results the inputs themselves only determine to that accuracy
    (one ulp of an input moves the result that far); note says why.
    """

    def __init__(self, want, ref, note=None, scipy=None, abs=None, rel=None):
        self.want, self.ref, self.note, self.scipy, self.abs, self.rel = want, ref, note, scipy, abs, rel


INVALID = re.compile(r"(numpy|scipy)[\w.()=']* (raises|rejects)|^the (window|percent must be in \[|trimmed|clamped|lag|"
                     r"slices|points|population standard|trial)|^(alpha|p) must be|^xp and fp|^cannot draw|"
                     r"^a negative sample")


class Err:
    """An expected error. want, if given, is the value returned with it.

    The ref is "invalid" when numpy or scipy reject the input too, and
    "convention" when they return a value where we return an error.
    """

    def __init__(self, err, note, want=None, ref=None):
        self.err, self.note, self.want = err, note, want
        self.ref = ref or ("invalid" if INVALID.search(note) else "convention")


def conv(want, note):
    """Our documented value where numpy/scipy give a different one."""
    return Val(want, "convention", note)


# ---------------------------------------------------------------------------
# Exact and high-precision helpers


def q(x):
    return Fraction(x)


def rnd(v):
    """Round a Fraction or mpf to the nearest float64, once."""
    if isinstance(v, mpmath.mpf):
        if mpmath.isnan(v):
            return NAN
        if mpmath.isinf(v):
            return INF if v > 0 else -INF
        if v == 0:
            return 0.0
        if mpmath.mag(v) < -1100:
            return 0.0 if v > 0 else -0.0
        if mpmath.mag(v) > 1100:
            return INF if v > 0 else -INF
        sign, man, exp, _ = v._mpf_
        v = Fraction((-1) ** sign * int(man)) * (Fraction(2) ** int(exp))
    if isinstance(v, int):
        v = Fraction(v)
    try:
        return v.numerator / v.denominator
    except OverflowError:
        return INF if v > 0 else -INF


def mp(v):
    """Fraction or float to mpf at the working precision."""
    if isinstance(v, Fraction):
        return mpmath.mpf(v.numerator) / v.denominator
    return mpmath.mpf(v)


def finite(*xs):
    for x in xs:
        if isinstance(x, (list, tuple)):
            if not finite(*x):
                return False
        elif isinstance(x, float) and not math.isfinite(x):
            return False
    return True


def has_nan(xs):
    return any(isinstance(x, float) and math.isnan(x) for x in xs)


def qmean(x):
    return sum(map(q, x)) / len(x)


def qmoment(x, k):
    m = qmean(x)
    return sum((q(v) - m) ** k for v in x) / len(x)


def qmedian(x):
    s = sorted(map(q, x))
    n = len(s)
    if n % 2:
        return s[n // 2]
    return (s[n // 2 - 1] + s[n // 2]) / 2


def fl(v):
    """numpy scalar or array to plain floats."""
    if isinstance(v, np.ndarray):
        if v.ndim == 0:
            return fl(v.item())
        return [fl(x) for x in v.tolist()]
    if isinstance(v, (list, tuple)):
        return [fl(x) for x in v]
    if isinstance(v, (np.integer,)):
        return int(v)
    if isinstance(v, (bool, np.bool_)):
        return bool(v)
    if isinstance(v, int):
        return v
    return float(v)


def ulps(a, b):
    if math.isnan(a) and math.isnan(b):
        return 0
    if math.isnan(a) or math.isnan(b) or math.isinf(a) or math.isinf(b):
        return 0 if a == b else math.inf
    ia = int.from_bytes(np.float64(a).tobytes(), "little", signed=True)
    ib = int.from_bytes(np.float64(b).tobytes(), "little", signed=True)
    if ia < 0:
        ia = -(ia & 0x7FFFFFFFFFFFFFFF)
    if ib < 0:
        ib = -(ib & 0x7FFFFFFFFFFFFFFF)
    return abs(ia - ib)


def differs(a, b, max_ulps=2):
    """True when scipy's value b differs from the reference a by more than max_ulps."""
    if isinstance(a, dict):
        return any(differs(a[k], b[k], max_ulps) for k in a)
    if isinstance(a, list):
        return len(a) != len(b) or any(differs(x, y, max_ulps) for x, y in zip(a, b))
    if isinstance(a, int) and not isinstance(a, bool):
        return a != b
    return ulps(a, b) > max_ulps


def exact(want, scipy_val, ref="exact", note=None):
    """A Val from an exact/mpmath reference, keeping scipy's value if it differs."""
    if isinstance(scipy_val, Raises):
        return Val(want, ref, note, "raises: " + scipy_val.msg)
    if isinstance(scipy_val, dict) and any(isinstance(v, Raises) for v in scipy_val.values()):
        return Val(want, ref, note, "raises")
    s = scipy_val if differs(want, scipy_val) else None
    return Val(want, ref, note, s)


def nprun(f, *a, **k):
    """Run a numpy/scipy reference; RAISES if it raises."""
    with np.errstate(all="ignore"), warnings.catch_warnings():
        warnings.simplefilter("ignore")
        try:
            return fl(f(*a, **k))
        except (ValueError, ZeroDivisionError, OverflowError, IndexError) as e:
            return Raises(str(e))


class Raises:
    def __init__(self, msg):
        self.msg = msg


# ---------------------------------------------------------------------------
# Inputs

rng = np.random.default_rng(20261221)
NORMAL200 = [float(v) for v in rng.normal(50, 12, 200).round(6)]
NORMAL200B = [float(v) for v in (np.array(NORMAL200) * 0.4 + rng.normal(0, 5, 200)).round(6)]

DATA = {
    "ordinary": [2.5, 1.0, 4.75, 3.0, 10.0],
    "ordinary_even": [3.2, 1.1, 8.7, 4.4, 5.5, 2.2],
    "negatives": [-5.0, -1.5, -3.0, -10.0, -0.25],
    "mixed_signs": [-2.5, 0.0, 3.75, -1.0, 8.0, 2.0],
    "ties": [1.0, 2.0, 2.0, 3.0, 3.0, 3.0, 4.0],
    "skewed": [1.0, 1.0, 1.0, 2.0, 2.0, 3.0, 5.0, 8.0, 13.0, 40.0],
    "empty": [],
    "single": [4.2],
    "pair": [1.0, 3.0],
    "triple": [1.0, 2.0, 7.0],
    "zeros": [0.0, 0.0, 0.0, 0.0],
    "constant": [3.3, 3.3, 3.3, 3.3],
    "nan": [1.0, NAN, 3.0, 2.0],
    "pos_inf": [1.0, INF, 3.0, 2.0],
    "neg_inf": [1.0, -INF, 3.0, 2.0],
    "both_inf": [-INF, 1.0, INF, 2.0],
    "subnormal": [5e-324, 1e-323, 2.5e-322, 4e-320],
    "subnormal_signs": [-4e-320, 5e-324, 1e-321, -1e-323],
    "near_min_normal": [2.2250738585072014e-308, 3e-308, 1.5e-307, 2.5e-308],
    "near_max": [1.7e308, 1.79e308, 1.6e308],
    "near_max_signs": [1.7e308, -1.79e308, 1.6e308, -1e308],
    "max_pair": [MAX, MAX],
    "offset_1e9": [1e9 + 4, 1e9 + 7, 1e9 + 13, 1e9 + 16],
    "wide_range": [5e-324, 1.0, 1e308],
    "normal200": NORMAL200,
}

POSITIVE = ["ordinary", "ordinary_even", "ties", "skewed", "single", "pair", "triple",
            "constant", "subnormal", "near_min_normal", "near_max", "max_pair", "offset_1e9",
            "wide_range", "normal200"]

PAIRS = {
    "ordinary": ([1.0, 2.0, 3.0, 4.0, 5.5], [2.1, 3.9, 6.2, 7.8, 10.5]),
    "negative_relation": ([1.0, 2.0, 3.0, 4.0, 5.0, 6.0], [9.5, 7.25, 8.0, 3.0, 2.5, -1.0]),
    "ties": ([1.0, 2.0, 2.0, 3.0, 3.0, 4.0], [1.0, 1.0, 2.0, 2.0, 5.0, 3.0]),
    "empty": ([], []),
    "empty_second": ([1.0, 2.0], []),
    "size_mismatch": ([1.0, 2.0, 3.0], [1.0, 2.0]),
    "single": ([2.0], [3.0]),
    "constant_x": ([2.0, 2.0, 2.0, 2.0], [1.0, 2.0, 3.0, 4.0]),
    "nan": ([1.0, NAN, 3.0, 4.0], [2.0, 3.0, 4.0, 1.0]),
    "pos_inf": ([1.0, INF, 3.0, 4.0], [2.0, 3.0, 4.0, 1.0]),
    "subnormal": ([5e-324, 1e-323, 1.5e-323, 4e-323], [1e-322, 4e-322, 2e-322, 9e-322]),
    "near_max": ([1.7e308, 1.79e308, 1.6e308, 1.65e308], [1.0e308, 1.5e308, 1.2e308, 1.1e308]),
    "near_max_signs": ([1.7e308, -1.79e308, 1.6e308, -1e308], [-1.0e308, 1.5e308, -1.2e308, 1.1e308]),
    "offset_1e9": ([1e9 + 1, 1e9 + 2, 1e9 + 3, 1e9 + 4], [1e9 + 4, 1e9 + 1, 1e9 + 9, 1e9 + 7]),
    "normal200": (NORMAL200, NORMAL200B),
}

ROWS = {}  # file -> {func: [rows]}
FILE_OF = {}
ALIASES = {}


def enc(v):
    if isinstance(v, bool) or v is None or isinstance(v, str):
        return v
    if isinstance(v, int):
        return v
    if isinstance(v, float):
        if math.isnan(v):
            return "NaN"
        if math.isinf(v):
            return "+Inf" if v > 0 else "-Inf"
        return v
    if isinstance(v, dict):
        return {k: enc(x) for k, x in v.items()}
    if isinstance(v, (list, tuple)):
        return [enc(x) for x in v]
    if isinstance(v, Raises):
        return "raises: " + v.msg
    raise TypeError(type(v))


def add(file, func, name, args, res):
    FILE_OF[func] = file
    row = {"name": name, "args": enc(list(args))}
    if isinstance(res, Val) and isinstance(res.want, Raises):
        raise SystemExit(f"{func}/{name}: numpy raises ({res.want.msg}); choose the expected value or error")
    if isinstance(res, Err):
        row["err"] = res.err
        if res.want is not None:
            row["want"] = enc(res.want)
        row["ref"] = res.ref
        row["note"] = res.note
    else:
        row["want"] = enc(res.want)
        row["ref"] = res.ref
        if res.note:
            row["note"] = res.note
        if res.abs is not None:
            row["abs"] = res.abs
        if res.rel is not None:
            row["rel"] = res.rel
        if res.scipy is not None:
            row["scipy"] = enc(res.scipy)
    rows = ROWS.setdefault(file, {}).setdefault(func, [])
    assert name not in {r["name"] for r in rows}, (func, name)
    rows.append(row)


def alias(func, *names):
    ALIASES.setdefault(func, []).extend(names)


EMPTY = Err("ErrEmptyInput", "numpy returns NaN with a warning for an empty input; we return an error")


# ---------------------------------------------------------------------------
# One slice -> float


def gen1(file, func, ref_fn, datasets=None, extra=None):
    for name in datasets or DATA:
        add(file, func, name, [DATA[name]], ref_fn(DATA[name]))
    for name, x in (extra or {}).items():
        add(file, func, name, [x], ref_fn(x))


def nonfinite_np(x, np_fn, ref):
    return Val(nprun(np_fn, np.array(x)), ref)


def ref_sum(x):
    if not x:
        return Err("ErrEmptyInput", "numpy.sum([]) is 0; we return an error", want=NAN)
    if not finite(x):
        return nonfinite_np(x, np.sum, "numpy.sum")
    return exact(rnd(sum(map(q, x))), nprun(np.sum, np.array(x)))


def ref_mean(x):
    if not x:
        return EMPTY
    if not finite(x):
        return nonfinite_np(x, np.mean, "numpy.mean")
    return exact(rnd(qmean(x)), nprun(np.mean, np.array(x)))


def ref_gmean(x):
    if not x:
        return EMPTY
    if has_nan(x):
        return Val(NAN, "scipy.stats.gmean")
    if any(v < 0 for v in x):
        return Err("ErrNegative", "scipy.stats.gmean returns NaN for negative values; we return an error")
    if any(v == 0 for v in x):
        return Err("ErrZero", "scipy.stats.gmean returns 0 when a value is zero; we return an error")
    if not finite(x):
        return Val(nprun(st.gmean, np.array(x)), "scipy.stats.gmean")
    m = mpmath.exp(mpmath.fsum(mpmath.log(mp(v)) for v in x) / len(x))
    return exact(rnd(m), nprun(st.gmean, np.array(x)), "mpmath")


def ref_hmean(x):
    if not x:
        return EMPTY
    if has_nan(x):
        return Val(NAN, "scipy.stats.hmean")
    if any(v < 0 for v in x):
        return Err("ErrNegative", "scipy.stats.hmean raises for negative values; we return an error")
    if any(v == 0 for v in x):
        return Err("ErrZero", "scipy.stats.hmean returns 0 when a value is zero; we return an error")
    if not finite(x):
        return Val(nprun(st.hmean, np.array(x)), "scipy.stats.hmean")
    return exact(rnd(len(x) / sum(1 / q(v) for v in x)), nprun(st.hmean, np.array(x)))


def ref_median(x):
    if not x:
        return EMPTY
    if not finite(x):
        return nonfinite_np(x, np.median, "numpy.median")
    return exact(rnd(qmedian(x)), nprun(np.median, np.array(x)))


def ref_max(x):
    if not x:
        return EMPTY
    return Val(nprun(np.max, np.array(x)), "numpy.max")


def ref_min(x):
    if not x:
        return EMPTY
    return Val(nprun(np.min, np.array(x)), "numpy.min")


def ref_range(x):
    if not x:
        return EMPTY
    if not finite(x):
        return nonfinite_np(x, np.ptp, "numpy.ptp")
    return exact(rnd(q(max(x)) - q(min(x))), nprun(np.ptp, np.array(x)))


def ref_argmax(x):
    if not x:
        return Err("ErrEmptyInput", "numpy.argmax raises for an empty input", want=-1)
    return Val(int(np.argmax(np.array(x))), "numpy.argmax")


def ref_argmin(x):
    if not x:
        return Err("ErrEmptyInput", "numpy.argmin raises for an empty input", want=-1)
    return Val(int(np.argmin(np.array(x))), "numpy.argmin")


def ref_var(ddof):
    def f(x):
        if not x:
            return EMPTY
        if ddof and len(x) == 1:
            return Err("ErrTooFew", "numpy.var(ddof=1) of one value is NaN; the n-1 divisor is zero", want=NAN)
        if not finite(x):
            return Val(nprun(np.var, np.array(x), ddof=ddof), "numpy.var")
        v = qmoment(x, 2) * len(x) / (len(x) - ddof)
        return exact(rnd(v), nprun(np.var, np.array(x), ddof=ddof))
    return f


def ref_std(ddof):
    def f(x):
        if not x:
            return EMPTY
        if ddof and len(x) == 1:
            return Err("ErrTooFew", "numpy.std(ddof=1) of one value is NaN; the n-1 divisor is zero", want=NAN)
        if not finite(x):
            return Val(nprun(np.std, np.array(x), ddof=ddof), "numpy.std")
        v = qmoment(x, 2) * len(x) / (len(x) - ddof)
        return exact(rnd(mpmath.sqrt(mp(v))), nprun(np.std, np.array(x), ddof=ddof), "mpmath")
    return f


def ref_mad(x):
    if not x:
        return EMPTY
    s = nprun(st.median_abs_deviation, np.array(x))
    if not finite(x):
        return Val(s, "scipy.stats.median_abs_deviation")
    m = qmedian(x)
    return exact(rnd(qmedian([abs(q(v) - m) for v in x])), s)


def qmedian_q(xs):
    s = sorted(xs)
    n = len(s)
    return s[n // 2] if n % 2 else (s[n // 2 - 1] + s[n // 2]) / 2


def ref_skew(bias):
    def f(x):
        if not x:
            return EMPTY
        n = len(x)
        if n < (2 if bias else 3):
            return Err("ErrEmptyInput", "scipy.stats.skew gives NaN for too few values; we return ErrEmptyInput (kept from before ErrTooFew)", want=NAN)
        s = nprun(st.skew, np.array(x), bias=bias)
        if not finite(x):
            return Val(s, "scipy.stats.skew")
        m2, m3 = qmoment(x, 2), qmoment(x, 3)
        if m2 == 0:
            return Err("ErrZero", "skewness of constant data is undefined; scipy returns NaN", want=NAN)
        g1 = mp(m3) / mpmath.power(mp(m2), 1.5)
        if not bias:
            g1 = g1 * mpmath.sqrt(n * (n - 1)) / (n - 2)
        return exact(rnd(g1), s, "mpmath")
    return f


def ref_kurt(bias):
    def f(x):
        if not x:
            return EMPTY
        n = len(x)
        if n < (2 if bias else 4):
            return Err("ErrEmptyInput", "scipy.stats.kurtosis gives NaN for too few values; we return ErrEmptyInput (kept from before ErrTooFew)", want=NAN)
        s = nprun(st.kurtosis, np.array(x), bias=bias)
        if not finite(x):
            return Val(s, "scipy.stats.kurtosis")
        m2, m4 = qmoment(x, 2), qmoment(x, 4)
        if m2 == 0:
            return Err("ErrZero", "kurtosis of constant data is undefined; scipy returns NaN", want=NAN)
        g2 = m4 / m2 ** 2 - 3
        if not bias:
            g2 = ((n + 1) * g2 + 6) * (n - 1) / ((n - 2) * (n - 3))
        return exact(rnd(g2), s)
    return f


def ref_cv(x):
    if not x:
        return EMPTY
    if len(x) == 1:
        return Err("ErrTooFew", "scipy.stats.variation(ddof=1) of one value is NaN")
    s = nprun(st.variation, np.array(x), ddof=1)
    if not finite(x):
        return Val(s, "scipy.stats.variation")
    m = qmean(x)
    if m == 0:
        return Err("ErrZero", "the coefficient of variation is undefined for a zero mean; scipy returns Inf")
    v = qmoment(x, 2) * len(x) / (len(x) - 1)
    return exact(rnd(mpmath.sqrt(mp(v)) / mp(m)), s, "mpmath")


def ref_sem(x):
    if not x:
        return EMPTY
    if len(x) == 1:
        return Err("ErrTooFew", "scipy.stats.sem of one value is NaN")
    s = nprun(st.sem, np.array(x))
    if not finite(x):
        return Val(s, "scipy.stats.sem")
    v = qmoment(x, 2) / (len(x) - 1)
    return exact(rnd(mpmath.sqrt(mp(v))), s, "mpmath")


def ref_rms(x):
    if not x:
        return EMPTY
    s = nprun(lambda a: np.sqrt(np.mean(a * a)), np.array(x))
    if not finite(x):
        return Val(s, "numpy.sqrt(numpy.mean(x*x))")
    v = sum(q(v) ** 2 for v in x) / len(x)
    return exact(rnd(mpmath.sqrt(mp(v))), s, "mpmath")


def ref_product(x):
    if not x:
        return Err("ErrEmptyInput", "numpy.prod([]) is 1; we return an error", want=NAN)
    s = nprun(np.prod, np.array(x))
    if not finite(x):
        return Val(s, "numpy.prod")
    p = Fraction(1)
    left = 1.0
    for v in x:
        p *= q(v)
        left *= v
    if math.isinf(left) != math.isinf(rnd(p)) or (left == 0) != (rnd(p) == 0):
        return conv(left, "multiplies left to right as documented, so a partial product can overflow or "
                          "underflow; numpy.prod does the same")
    return exact(rnd(p), s)


def ref_entropy(x):
    if not x:
        return EMPTY
    s = nprun(st.entropy, np.array(x))
    if has_nan(x):
        return Val(NAN, "scipy.stats.entropy")
    if any(v < 0 for v in x):
        return Err("ErrNegative", "scipy.stats.entropy returns -Inf or NaN for negative values")
    if all(v == 0 for v in x):
        return Err("ErrZero", "scipy.stats.entropy returns NaN when every value is zero")
    if not finite(x):
        return Val(s, "scipy.stats.entropy")
    tot = sum(map(q, x))
    h = mpmath.mpf(0)
    for v in x:
        if v:
            p = mp(q(v) / tot)
            h -= p * mpmath.log(p)
    return exact(rnd(h), s, "mpmath")


# Quartile: our method splits the sorted data into halves (excluding the median
# for odd n) and takes the median of each half (Tukey's hinges for even n,
# Moore and McCabe's method). numpy has no such method.
QUARTILE_REF = "convention"
QUARTILE_NOTE = ("Q1 and Q3 are the medians of the lower and upper halves, leaving out the "
                 "middle value for odd n (Moore and McCabe); numpy.percentile has no such method")


def quartiles_q(x):
    s = sorted(map(q, x))
    n = len(s)
    c1 = n // 2
    c2 = n // 2 if n % 2 == 0 else c1 + 1
    return qmedian_q(s[:c1]), qmedian_q(s), qmedian_q(s[c2:])


def quartiles_np(x):
    s = sorted(x)
    n = len(s)
    c1 = n // 2
    c2 = n // 2 if n % 2 == 0 else c1 + 1
    return [nprun(np.median, np.array(s[:c1])), nprun(np.median, np.array(s)), nprun(np.median, np.array(s[c2:]))]


def ref_quartile(x):
    if len(x) < 2:
        return Err("ErrEmptyInput", "quartiles need at least two values")
    if has_nan(x):
        return Val({"Q1": NAN, "Q2": NAN, "Q3": NAN}, "numpy.median", "a NaN makes every quartile NaN")
    if not finite(x):
        a, b, c = quartiles_np(x)
        return Val({"Q1": a, "Q2": b, "Q3": c}, QUARTILE_REF, QUARTILE_NOTE)
    a, b, c = quartiles_q(x)
    return Val({"Q1": rnd(a), "Q2": rnd(b), "Q3": rnd(c)}, QUARTILE_REF, QUARTILE_NOTE)


def quartile_derived(fn_q, fn_f):
    def f(x):
        if len(x) < 2:
            return Err("ErrEmptyInput", "quartiles need at least two values", want=NAN)
        if has_nan(x):
            return Val(NAN, QUARTILE_REF, QUARTILE_NOTE)
        if not finite(x):
            return Val(nprun(lambda: fn_f(*quartiles_np(x))), QUARTILE_REF, QUARTILE_NOTE)
        return Val(rnd(fn_q(*quartiles_q(x))), QUARTILE_REF, QUARTILE_NOTE)
    return f


def ref_outliers(x):
    if not x:
        return EMPTY
    if len(x) < 2:
        return Err("ErrEmptyInput", "quartiles need at least two values")
    if not finite(x):
        q1, _, q3 = [np.float64(v) for v in quartiles_np(x)]
    else:
        q1, _, q3 = [np.float64(rnd(v)) for v in quartiles_q(x)]
    with np.errstate(all="ignore"):
        iqr = q3 - q1
        lif, uif = q1 - 1.5 * iqr, q3 + 1.5 * iqr
        lof, uof = q1 - 3 * iqr, q3 + 3 * iqr
    mild, extreme = [], []
    for v in sorted(x):
        if v < lof or v > uof:
            extreme.append(v)
        elif v < lif or v > uif:
            mild.append(v)
    return Val({"Mild": mild, "Extreme": extreme}, "convention",
               "Tukey fences 1.5 and 3 IQR from the quartiles of Quartile, in float64")


def ref_mode(x):
    if not x:
        return EMPTY
    if len(x) == 1:
        return Val(list(x), "statistics.multimode")
    c = Counter(x)
    top = max(c.values())
    modes = sorted(v for v, k in c.items() if k == top)
    if top == 1 or (len(modes) * top == len(x) and top != len(x)):
        return conv([], "when every distinct value is equally common there is no mode; "
                        "statistics.multimode returns all of them and scipy.stats.mode the smallest")
    return Val(modes, "statistics.multimode")


def run_one_slice():
    f = "descriptive"
    gen1(f, "Sum", ref_sum)
    gen1(f, "Mean", ref_mean, extra={"cancel_huge": [MAX, -MAX, 1.0], "max_many": [MAX] * 5})
    gen1(f, "GeometricMean", ref_gmean, extra={"with_zero": [1.0, 0.0, 4.0], "with_negative": [1.0, -2.0, 4.0],
                                              "huge_product": [1e300, 1e300, 1e300, 1e-10]})
    gen1(f, "HarmonicMean", ref_hmean, extra={"with_zero": [1.0, 0.0, 4.0], "with_negative": [1.0, -2.0, 4.0]})
    gen1(f, "Median", ref_median)
    gen1(f, "Max", ref_max)
    gen1(f, "Min", ref_min)
    gen1(f, "Range", ref_range)
    gen1(f, "ArgMax", ref_argmax, extra={"nan_first_of_two": [NAN, 5.0, NAN]})
    gen1(f, "ArgMin", ref_argmin, extra={"nan_first_of_two": [NAN, 5.0, NAN]})
    gen1(f, "PopulationVariance", ref_var(0))
    alias("PopulationVariance", "Variance", "VarP")
    gen1(f, "SampleVariance", ref_var(1))
    alias("SampleVariance", "VarS")
    gen1(f, "StandardDeviationPopulation", ref_std(0))
    alias("StandardDeviationPopulation", "StandardDeviation", "StdDevP")
    gen1(f, "StandardDeviationSample", ref_std(1))
    alias("StandardDeviationSample", "StdDevS")
    gen1(f, "MedianAbsoluteDeviationPopulation", ref_mad)
    alias("MedianAbsoluteDeviationPopulation", "MedianAbsoluteDeviation")
    gen1(f, "PopulationSkewness", ref_skew(True))
    alias("PopulationSkewness", "Skewness")
    gen1(f, "SampleSkewness", ref_skew(False))
    gen1(f, "PopulationKurtosis", ref_kurt(True))
    alias("PopulationKurtosis", "Kurtosis")
    gen1(f, "SampleKurtosis", ref_kurt(False))
    gen1(f, "CoefficientOfVariation", ref_cv, extra={"zero_mean": [-1.0, 1.0, -2.0, 2.0]})
    gen1(f, "SEM", ref_sem)
    gen1(f, "RMS", ref_rms)
    gen1(f, "Product", ref_product, extra={"overflow": [1e200, 1e200, 1e-100], "underflow": [1e-200, 1e-200, 1e100]})
    gen1(f, "Entropy", ref_entropy, extra={"with_zero": [0.0, 1.0, 3.0], "with_negative": [1.0, -1.0, 3.0],
                                            "one_and_tiny": [1.0, 5e-324]})
    gen1(f, "Mode", ref_mode, extra={"bimodal": [1.0, 2.0, 2.0, 3.0, 3.0, 4.0], "all_same_count": [1.0, 1.0, 2.0, 2.0]})

    f = "quartile"
    gen1(f, "Quartile", ref_quartile)
    gen1(f, "InterQuartileRange", quartile_derived(lambda a, b, c: c - a, lambda a, b, c: c - a))
    gen1(f, "Midhinge", quartile_derived(lambda a, b, c: (a + c) / 2, lambda a, b, c: (a + c) / 2))
    gen1(f, "Trimean", quartile_derived(lambda a, b, c: (a + 2 * b + c) / 4, lambda a, b, c: (a + 2 * b + c) / 4))
    gen1(f, "QuartileOutliers", ref_outliers, extra={"outliers": [-40.0, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 12.0, 30.0]})


# ---------------------------------------------------------------------------
# One slice -> slice


def cum_exact(x):
    out, acc = [], Fraction(0)
    for v in x:
        acc += q(v)
        out.append(rnd(acc))
    return out


def ref_diff(x):
    if not x:
        return EMPTY
    if len(x) == 1:
        return Val([], "numpy.diff")
    s = nprun(np.diff, np.array(x))
    if not finite(x):
        return Val(s, "numpy.diff")
    return exact([rnd(q(b) - q(a)) for a, b in zip(x, x[1:])], s)


def ref_pct(x):
    if not x:
        return EMPTY
    if len(x) == 1:
        return Val([], "pandas pct_change")
    a = np.array(x)
    s = nprun(lambda: (a[1:] - a[:-1]) / a[:-1])
    if not finite(x) or any(v == 0 for v in x[:-1]):
        return Val(s, "(x[i]-x[i-1])/x[i-1] in numpy")
    return exact([rnd((q(b) - q(a)) / q(a)) for a, b in zip(x, x[1:])], s)


def ref_rank(x):
    if not x:
        return EMPTY
    return Val(nprun(st.rankdata, np.array(x)), "scipy.stats.rankdata")


def ref_rescale(x):
    if not x:
        return EMPTY
    a = np.array(x)
    s = nprun(lambda: (a - a.min()) / (a.max() - a.min()))
    if has_nan(x):
        return Val(s, "(x-min)/(max-min) in numpy")
    if min(x) == max(x):
        return Err("ErrZero", "constant data has zero range; numpy gives NaN")
    if not finite(x):
        return Val(s, "(x-min)/(max-min) in numpy")
    lo, hi = q(min(x)), q(max(x))
    return exact([rnd((q(v) - lo) / (hi - lo)) for v in x], s)


def ref_sigmoid(x):
    if not x:
        return EMPTY
    s = nprun(sp.expit, np.array(x))
    if not finite(x):
        return Val(s, "scipy.special.expit")
    return exact([rnd(1 / (1 + mpmath.exp(-mp(v)))) for v in x], s, "mpmath")


def ref_softmax(x):
    if not x:
        return EMPTY
    s = nprun(sp.softmax, np.array(x))
    if not finite(x):
        return Val(s, "scipy.special.softmax")
    m = max(x)
    e = [mpmath.exp(mp(v) - mp(m)) for v in x]
    t = mpmath.fsum(e)
    return exact([rnd(v / t) for v in e], s, "mpmath")


def ref_zscore(x):
    if not x:
        return EMPTY
    if len(x) == 1:
        return Err("ErrTooFew", "scipy.stats.zscore(ddof=1) of one value is NaN")
    s = nprun(st.zscore, np.array(x), ddof=1)
    if not finite(x):
        return Val(s, "scipy.stats.zscore")
    m = qmean(x)
    v = qmoment(x, 2) * len(x) / (len(x) - 1)
    if v == 0:
        return Err("ErrZero", "constant data has zero standard deviation; scipy gives NaN")
    sd = mpmath.sqrt(mp(v))
    return exact([rnd(mp(q(a) - m) / sd) for a in x], s, "mpmath")


def ref_cummax(x):
    if not x:
        return EMPTY
    return Val(nprun(np.maximum.accumulate, np.array(x)), "numpy.maximum.accumulate")


def ref_cummin(x):
    if not x:
        return EMPTY
    return Val(nprun(np.minimum.accumulate, np.array(x)), "numpy.minimum.accumulate")


def ref_cumsum(x):
    if not x:
        return EMPTY
    s = nprun(np.cumsum, np.array(x))
    if not finite(x):
        return Val(s, "numpy.cumsum")
    return exact(cum_exact(x), s)


def ref_cumprod(x):
    if not x:
        return EMPTY
    s = nprun(np.cumprod, np.array(x))
    if not finite(x):
        return Val(s, "numpy.cumprod")
    out, acc = [], Fraction(1)
    for v in x:
        acc *= q(v)
        out.append(rnd(acc))
    return exact(out, s)


def run_slices():
    f = "transform"
    gen1(f, "CumulativeSum", ref_cumsum)
    gen1(f, "CumulativeProduct", ref_cumprod)
    gen1(f, "CumulativeMax", ref_cummax, extra={"nan_first": [NAN, 1.0, 2.0]})
    gen1(f, "CumulativeMin", ref_cummin, extra={"nan_first": [NAN, 1.0, 2.0]})
    gen1(f, "Diff", ref_diff)
    gen1(f, "PercentChange", ref_pct, extra={"zero_denominator": [0.0, 1.0, 0.0, 0.0, -2.0]})
    gen1(f, "Rank", ref_rank)
    gen1(f, "Rescale", ref_rescale)
    gen1(f, "Sigmoid", ref_sigmoid, extra={"large": [-800.0, -40.0, 40.0, 800.0]})
    gen1(f, "SoftMax", ref_softmax, extra={"large": [1000.0, 1001.0, 999.0], "very_negative": [-1000.0, -1001.0]})
    gen1(f, "ZScore", ref_zscore)


# ---------------------------------------------------------------------------
# One slice and a parameter


def ref_percentile(x, p):
    if not x:
        return EMPTY
    if math.isnan(p) or p < 0 or p > 100:
        return Err("ErrBounds", "numpy.percentile raises for a percent outside [0, 100]")
    if p == 0:
        return Err("ErrBounds", "Percentile rejects a percent of 0, where numpy returns the minimum; "
                                "PercentileNearestRank accepts it")
    s = nprun(np.percentile, np.array(x), p)
    if has_nan(x):
        return Val(NAN, "numpy.percentile")
    if not finite(x):
        srt = sorted(x)
        r = p / 100 * (len(x) - 1)
        k = math.floor(r)
        f = r - k
        if k + 1 >= len(x) or f == 0 or srt[k] == srt[k + 1]:
            v = srt[k]
        else:
            v = (1 - f) * srt[k] + f * srt[k + 1]
        note = None
        if not (v == s or (math.isnan(v) and math.isnan(s))):
            note = ("an infinite neighbor is weighted separately, (1-f)*a + f*b, as documented; "
                    "numpy's a + (b-a)*f gives NaN")
        return Val(v, "convention" if note else "numpy.percentile", note, scipy=s if note else None)
    srt = sorted(map(q, x))
    r = q(p) / 100 * (len(x) - 1)
    k = math.floor(r)
    fr = r - k
    v = srt[k] if k + 1 >= len(x) else srt[k] + fr * (srt[k + 1] - srt[k])
    return exact(rnd(v), s)


def ref_nearest_rank(x, p):
    if not x:
        return EMPTY
    if math.isnan(p) or p < 0 or p > 100:
        return Err("ErrBounds", "the percent must be in [0, 100]")
    if has_nan(x):
        return Val(NAN, "convention", "a NaN has no rank")
    s = sorted(x)
    n = len(s)
    if p == 100:
        return Val(s[-1], "numpy.percentile(method='inverted_cdf')")
    # The percent is the decimal written (64.4), not its float64 value
    # (64.400000000000006), as the doc comment says since #191.
    r = max(1, math.ceil(n * Fraction(repr(p)) / 100))
    want = s[r - 1]
    npv = nprun(np.percentile, np.array(x), p, method="inverted_cdf")
    if npv == want:
        return Val(want, "numpy.percentile(method='inverted_cdf')")
    return Val(want, "exact", DECIMAL_NOTE, scipy=npv)


DECIMAL_NOTE = ("nearest rank ceil(n*p/100) with p the decimal written, not its float64 value, "
                "as documented since #191; numpy uses the float64")


def ref_pos(x, score):
    if not x:
        return EMPTY
    if math.isnan(score):
        return Err("ErrBounds", "scipy.stats.percentileofscore returns NaN for a NaN score")
    return Val(nprun(st.percentileofscore, np.array(x), score, kind="mean"), "scipy.stats.percentileofscore(kind='mean')")


def ref_trim(x, p):
    if not x:
        return EMPTY
    if math.isnan(p) or p < 0 or p >= 0.5:
        return Err("ErrBounds", "the trimmed fraction must be in [0, 0.5)")
    s = nprun(st.trim_mean, np.array(x), p)
    if has_nan(x):
        return Val(NAN, "scipy.stats.trim_mean", "a NaN propagates, as in Mean")
    if not finite(x):
        return Val(s, "scipy.stats.trim_mean")
    k = int(math.floor(len(x) * p))
    srt = sorted(map(q, x))[k:len(x) - k]
    return exact(rnd(sum(srt) / len(srt)), s)


def ref_winsor(x, p):
    if not x:
        return EMPTY
    if math.isnan(p) or p < 0 or p >= 0.5:
        return Err("ErrBounds", "the clamped fraction must be in [0, 0.5)")
    r = st.mstats.winsorize(np.array(x), limits=(p, p))
    return Val(fl(np.asarray(r)), "scipy.stats.mstats.winsorize")


def ref_ewma(x, a):
    if not x:
        return EMPTY
    if math.isnan(a) or a <= 0 or a > 1:
        return Err("ErrBounds", "alpha must be in (0, 1]")
    out = [x[0]]
    for v in x[1:]:
        out.append(a * v + (1 - a) * out[-1])
    if not finite(x):
        return Val(out, "recurrence in float64 (pandas ewm(alpha, adjust=False).mean())")
    acc = q(x[0])
    ex = [rnd(acc)]
    for v in x[1:]:
        acc = q(a) * q(v) + (1 - q(a)) * acc
        ex.append(rnd(acc))
    return exact(ex, out, note="the exact recurrence of pandas ewm(alpha, adjust=False)")


def ref_clip(x, lo, hi):
    if not x:
        return EMPTY
    if math.isnan(lo) or math.isnan(hi) or lo > hi:
        return Err("ErrBounds", "numpy.clip accepts min > max and NaN bounds; we reject them")
    return Val(nprun(np.clip, np.array(x), lo, hi), "numpy.clip")


def ref_autocorr(x, lag):
    if not x:
        return Err("ErrEmptyInput", "no data", want=0.0)
    if lag < 0 or lag >= len(x):
        return Err("ErrBounds", "the lag must be in [0, len)", want=0.0)
    a = np.array(x)
    m = a.mean()
    s = nprun(lambda: np.sum((a[lag:] - m) * (a[:len(a) - lag] - m)) / np.sum((a - m) ** 2))
    if not finite(x):
        return Val(s, "statsmodels acf formula in numpy")
    mq = qmean(x)
    den = sum((q(v) - mq) ** 2 for v in x)
    if den == 0:
        return Err("ErrZero", "constant data has no autocorrelation; numpy gives NaN", want=0.0)
    num = sum((q(x[i]) - mq) * (q(x[i - lag]) - mq) for i in range(lag, len(x)))
    return exact(rnd(num / den), s, note="statsmodels acf: sum((x[i]-m)(x[i-lag]-m)) / sum((x-m)^2)")


def ref_moving(name, np_fn, exact_fn, min_window=1):
    def f(x, w):
        if not x:
            return EMPTY
        if w < min_window or w > len(x):
            return Err("ErrBounds", "the window must fit the input" + (" and hold two values for a sample standard deviation" if min_window == 2 else ""))
        wins = [x[i:i + w] for i in range(len(x) - w + 1)]
        s = [nprun(np_fn, np.array(v)) for v in wins]
        if not finite(x) or exact_fn is None:
            return Val(s, name)
        return exact([rnd(exact_fn(v)) for v in wins], s)
    return f


def mstd(v):
    return mpmath.sqrt(mp(qmoment(v, 2) * len(v) / (len(v) - 1)))


def ref_hist(x, bins):
    if not x:
        return EMPTY
    if bins < 1:
        return Err("ErrBounds", "numpy.histogram raises for fewer than one bin")
    if has_nan(x):
        return Err("ErrNaN", "numpy.histogram raises for NaN input")
    if not finite(x):
        lo, hi = min(x), max(x)
        edges = [lo] + [hi] * bins
        counts = [0] * bins
        for v in x:
            i = max(i for i in range(bins + 1) if edges[i] <= v)
            counts[min(i, bins - 1)] += 1
        return Val({"counts": counts, "edges": edges}, "convention",
                   "edges[0] is the minimum and the other edges are infinite; numpy raises for an infinite range")
    lo, hi = q(min(x)), q(max(x))
    if lo == hi:
        lo, hi = lo - Fraction(1, 2), hi + Fraction(1, 2)
    edges = [rnd(lo + (hi - lo) * i / bins) for i in range(bins + 1)]
    counts = [0] * bins
    for v in x:
        i = max(i for i in range(bins + 1) if edges[i] <= v)
        counts[min(i, bins - 1)] += 1
    want = {"counts": counts, "edges": edges}
    try:
        c, e = np.histogram(np.array(x), bins=bins)
        s = {"counts": fl(c), "edges": fl(e)}
    except ValueError as err:
        return Val(want, "exact", f"numpy.histogram raises: {err}")
    return exact(want, s, note="equal-width bins over [min, max] (min-0.5, max+0.5 for constant data) like numpy.histogram")


def run_params():
    f = "percentile"
    for p in [0.0, 25.0, 50.0, 90.0, 100.0, 33.3, -1.0, 101.0, NAN]:
        for name in ["ordinary", "ordinary_even", "ties", "single", "empty", "nan", "pos_inf", "neg_inf",
                     "both_inf", "subnormal", "near_max_signs", "max_pair", "normal200"]:
            nm = f"{name}_p{p:g}"
            add(f, "Percentile", nm, [DATA[name], p], ref_percentile(DATA[name], p))
            add(f, "PercentileNearestRank", nm, [DATA[name], p], ref_nearest_rank(DATA[name], p))
    ranks = {"one_to_250_p64.4": (250, 64.4), "one_to_1000_p99.9": (1000, 99.9), "one_to_100_p7": (100, 7.0),
             "one_to_100_p0.1": (100, 0.1), "one_to_10_p30": (10, 30.0)}
    for nm, (n, p) in ranks.items():
        x = [float(i) for i in range(1, n + 1)]
        add(f, "PercentileNearestRank", nm, [x, p], ref_nearest_rank(x, p))
        add("weighted", "PercentileWeighted", nm, [x, [1.0] * n, p], ref_pweighted(x, [1.0] * n, p))
        add("weighted", "PercentileWeighted", nm + "_tenths", [x, [0.1] * n, p], ref_pweighted(x, [0.1] * n, p))
    for score in [0.0, 1.0, 3.0, 3.3, 100.0, -INF, INF, NAN]:
        for name in ["ordinary", "ties", "single", "empty", "nan", "pos_inf", "constant", "normal200"]:
            add(f, "PercentileOfScore", f"{name}_s{score:g}", [DATA[name], score], ref_pos(DATA[name], score))

    f = "robust"
    for p in [0.0, 0.1, 0.2, 0.25, 0.49, 0.5, -0.1, NAN]:
        for name in ["ordinary", "skewed", "ties", "single", "empty", "nan", "pos_inf", "both_inf",
                     "near_max", "near_max_signs", "subnormal", "normal200"]:
            add(f, "TrimmedMean", f"{name}_p{p:g}", [DATA[name], p], ref_trim(DATA[name], p))
            add(f, "Winsorize", f"{name}_p{p:g}", [DATA[name], p], ref_winsor(DATA[name], p))

    f = "transform"
    for a in [0.3, 1.0, 0.5, 1e-300, 0.0, 1.5, NAN]:
        for name in ["ordinary", "negatives", "single", "empty", "nan", "pos_inf", "both_inf", "near_max_signs", "subnormal"]:
            add(f, "EWMA", f"{name}_a{a:g}", [DATA[name], a], ref_ewma(DATA[name], a))
    for lo, hi in [(1.5, 4.0), (-INF, 2.0), (3.0, 3.0), (5.0, 1.0), (NAN, 1.0), (0.0, NAN), (-MAX, MAX)]:
        for name in ["ordinary", "mixed_signs", "empty", "nan", "both_inf", "near_max_signs"]:
            add(f, "Clip", f"{name}_{lo:g}_{hi:g}", [DATA[name], lo, hi], ref_clip(DATA[name], lo, hi))

    f = "correlation"
    for lag in [0, 1, 2, 3, -1, 5]:
        for name in ["ordinary", "ordinary_even", "ties", "skewed", "single", "empty", "constant", "nan", "pos_inf",
                     "subnormal", "near_max_signs", "max_pair", "offset_1e9", "normal200"]:
            add(f, "AutoCorrelation", f"{name}_lag{lag}", [DATA[name], lag], ref_autocorr(DATA[name], lag))

    f = "moving"
    movers = [
        ("MovingAverage", "numpy.mean over sliding windows", np.mean, qmean, 1),
        ("MovingSum", "numpy.sum over sliding windows", np.sum, lambda v: sum(map(q, v)), 1),
        ("MovingMax", "numpy.max over sliding windows", np.max, None, 1),
        ("MovingMin", "numpy.min over sliding windows", np.min, None, 1),
        ("MovingMedian", "numpy.median over sliding windows", np.median, qmedian, 1),
        ("MovingStdDev", "numpy.std(ddof=1) over sliding windows", lambda v: np.std(v, ddof=1), mstd, 2),
    ]
    for fn, ref, npf, exf, mw in movers:
        r = ref_moving(ref, npf, exf, mw)
        for w in [1, 2, 3, 0, 7]:
            for name in ["ordinary", "ordinary_even", "single", "empty", "nan", "pos_inf", "both_inf",
                         "near_max_signs", "subnormal", "offset_1e9"]:
                add(f, fn, f"{name}_w{w}", [DATA[name], w], r(DATA[name], w))

    f = "histogram"
    for bins in [1, 3, 4, 10, 0, -1]:
        for name in ["ordinary", "ordinary_even", "ties", "single", "empty", "constant", "nan", "pos_inf",
                     "negatives", "subnormal", "near_max_signs", "normal200"]:
            add(f, "Histogram", f"{name}_b{bins}", [DATA[name], bins], ref_hist(DATA[name], bins))


# ---------------------------------------------------------------------------
# Two slices


def gen2(file, func, ref_fn, extra=None):
    for name, (a, b) in PAIRS.items():
        add(file, func, name, [a, b], ref_fn(a, b))
    for name, (a, b) in (extra or {}).items():
        add(file, func, name, [a, b], ref_fn(a, b))


def two_checks(a, b, too_few=None, want=NAN):
    if not a or not b:
        return Err("ErrEmptyInput", "numpy raises or returns NaN for empty input", want=want)
    if len(a) != len(b):
        return Err("ErrSize", "the slices must be the same length", want=want)
    if too_few is not None and len(a) < too_few:
        return Err("ErrTooFew", "undefined for a single pair; numpy returns NaN", want=0.0 if want == 0.0 else want)
    return None


def pearson_q(a, b):
    ma, mb = qmean(a), qmean(b)
    sab = sum((q(x) - ma) * (q(y) - mb) for x, y in zip(a, b))
    saa = sum((q(x) - ma) ** 2 for x in a)
    sbb = sum((q(y) - mb) ** 2 for y in b)
    return sab, saa, sbb


def ref_corr(a, b):
    e = two_checks(a, b, 2)
    if e:
        if e.err == "ErrTooFew":
            return Err("ErrTooFew", "the correlation of one pair is undefined; scipy returns NaN. 0 keeps the value callers that ignore err saw before", want=0.0)
        return e
    s = nprun(lambda: np.corrcoef(a, b)[0, 1])
    if not finite(a, b):
        return Val(s, "numpy.corrcoef")
    sab, saa, sbb = pearson_q(a, b)
    if saa == 0 or sbb == 0:
        return Err("ErrZero", "the correlation of constant data is undefined; scipy returns NaN. 0 keeps the value callers that ignore err saw before", want=0.0)
    return exact(rnd(mp(sab) / mpmath.sqrt(mp(saa) * mp(sbb))), s, "mpmath")


def rankdata_q(x):
    return [q(v) for v in st.rankdata(x)]


def ref_spearman(a, b):
    e = two_checks(a, b, 2)
    if e:
        if e.err == "ErrTooFew":
            return Err("ErrTooFew", "the correlation of one pair is undefined; scipy returns NaN", want=0.0)
        return e
    if has_nan(a) or has_nan(b):
        return Val(NAN, "scipy.stats.spearmanr")
    s = nprun(lambda: st.spearmanr(a, b).statistic)
    ra, rb = [float(v) for v in st.rankdata(a)], [float(v) for v in st.rankdata(b)]
    sab, saa, sbb = pearson_q(ra, rb)
    if saa == 0 or sbb == 0:
        return Err("ErrZero", "the correlation of constant data is undefined; scipy returns NaN", want=0.0)
    return exact(rnd(mp(sab) / mpmath.sqrt(mp(saa) * mp(sbb))), s, "mpmath",
                 note="Pearson correlation of scipy.stats.rankdata ranks")


def ref_kendall(a, b):
    e = two_checks(a, b, 2)
    if e:
        if e.err == "ErrTooFew":
            return Err("ErrTooFew", "tau-b of one pair is undefined; scipy returns NaN", want=0.0)
        return e
    if has_nan(a) or has_nan(b):
        return Val(NAN, "scipy.stats.kendalltau")
    s = nprun(lambda: st.kendalltau(a, b).statistic)
    n = len(a)
    conc = disc = ta = tb = 0
    for i in range(n):
        for j in range(i + 1, n):
            dx = (a[i] > a[j]) - (a[i] < a[j])
            dy = (b[i] > b[j]) - (b[i] < b[j])
            if dx == 0 and dy == 0:
                continue
            if dx == 0:
                ta += 1
            elif dy == 0:
                tb += 1
            elif dx == dy:
                conc += 1
            else:
                disc += 1
    n1, n2 = conc + disc + ta, conc + disc + tb
    if n1 == 0 or n2 == 0:
        return Err("ErrZero", "tau-b of constant data is undefined; scipy returns NaN", want=0.0)
    return exact(rnd((conc - disc) / mpmath.sqrt(mpmath.mpf(n1) * n2)), s, "mpmath")


def ref_cov(ddof):
    def f(a, b):
        e = two_checks(a, b, 2 if ddof else None)
        if e:
            return e
        s = nprun(lambda: np.cov(a, b, ddof=ddof)[0, 1])
        if not finite(a, b):
            return Val(s, "numpy.cov")
        ma, mb = qmean(a), qmean(b)
        c = sum((q(x) - ma) * (q(y) - mb) for x, y in zip(a, b)) / (len(a) - ddof)
        return exact(rnd(c), s)
    return f


def ref_dist(kind):
    def f(a, b):
        if not a or not b:
            return EMPTY
        if len(a) != len(b):
            return Err("ErrSize", "the points must have the same dimension")
        fn = {"euclidean": lambda u, v: np.linalg.norm(np.subtract(u, v)),
              "cityblock": lambda u, v: np.sum(np.abs(np.subtract(u, v))),
              "chebyshev": lambda u, v: np.max(np.abs(np.subtract(u, v)))}[kind]
        if not finite(a, b):
            return Val(nprun(fn, a, b), f"numpy (scipy.spatial.distance.{kind} rejects non-finite input)")
        s = nprun(getattr(distance, kind), a, b)
        d = [abs(q(x) - q(y)) for x, y in zip(a, b)]
        if kind == "euclidean":
            v = mpmath.sqrt(mp(sum(x * x for x in d)))
        elif kind == "cityblock":
            v = sum(d)
        else:
            v = max(d)
        return exact(rnd(v), s, "mpmath" if kind == "euclidean" else "exact")
    return f


def ref_minkowski(a, b, p):
    if not a or not b:
        return EMPTY
    if len(a) != len(b):
        return Err("ErrSize", "the points must have the same dimension")
    if math.isnan(p) or p < 0:
        return Err("ErrBounds", "scipy rejects p <= 0")
    if p == 0:
        return Err("ErrInfValue", "1/p is infinite; scipy rejects p <= 0")
    if not finite(a, b):
        d = np.abs(np.subtract(a, b))
        v = nprun(lambda: np.max(d) if math.isinf(p) else np.sum(d ** p) ** (1 / p))
    elif math.isinf(p):
        v = rnd(max(abs(q(x) - q(y)) for x, y in zip(a, b)))
    else:
        v = rnd(mpmath.power(mpmath.fsum(mpmath.power(abs(mp(q(x) - q(y))), p) for x, y in zip(a, b)), 1 / mpmath.mpf(p)))
    if math.isinf(v) and v > 0:
        return Err("ErrInfValue", "an infinite distance returns NaN with ErrInfValue; scipy returns inf or "
                                  "rejects non-finite input", want=NAN)
    if not finite(a, b):
        return Val(v, "numpy (scipy.spatial.distance.minkowski rejects non-finite input)")
    s = nprun(distance.minkowski, a, b, p)
    if math.isinf(p):
        return exact(rnd(max(abs(q(x) - q(y)) for x, y in zip(a, b))), s, note="the limit p -> Inf is the Chebyshev distance")
    d = [abs(mp(q(x) - q(y))) for x, y in zip(a, b)]
    v = mpmath.power(mpmath.fsum(mpmath.power(x, p) for x in d), 1 / mpmath.mpf(p))
    return exact(rnd(v), s, "mpmath")


def ref_wmean(a, w):
    if not a or not w:
        return EMPTY
    if len(a) != len(w):
        return Err("ErrSize", "the slices must be the same length")
    if has_nan(w) or has_nan(a):
        return Val(NAN, "numpy.average")
    if any(v < 0 for v in w):
        return Err("ErrNegative", "numpy.average accepts negative weights; we reject them")
    if all(v == 0 for v in w):
        return Err("ErrZero", "numpy.average raises when the weights sum to zero")
    s = nprun(np.average, np.array(a), weights=np.array(w))
    if not finite(a, w):
        return Val(s, "numpy.average")
    v = sum(q(x) * q(y) for x, y in zip(a, w)) / sum(map(q, w))
    return exact(rnd(v), s)


def ref_pweighted(a, w, p):
    if not a or not w:
        return EMPTY
    if len(a) != len(w):
        return Err("ErrSize", "the slices must be the same length")
    if math.isnan(p) or p <= 0 or p > 100:
        return Err("ErrBounds", "the percent must be in (0, 100]")
    if has_nan(a) or has_nan(w):
        return Val(NAN, "convention", "a NaN in the data or the weights makes the result NaN; numpy raises for NaN weights")
    if any(v < 0 for v in w):
        return Err("ErrNegative", "numpy raises for negative weights")
    if all(v == 0 for v in w):
        return Err("ErrBounds", "numpy raises when all the weights are zero")
    if not finite(w):
        vals = {x for x, y in zip(a, w) if math.isinf(y)}
        if len(vals) > 1:
            return Err("ErrBounds", "infinite weights on different values leave the percentile undefined; numpy raises for infinite weights")
        return conv(vals.pop(), "infinite weights that all sit on one value hold all the mass; numpy raises for infinite weights")
    # Exact inverted CDF.
    pairs = sorted(zip(a, w))
    tot = sum(q(y) for _, y in pairs)
    target = Fraction(repr(p)) / 100 * tot
    acc = Fraction(0)
    want = pairs[-1][0]
    for x, y in pairs:
        acc += q(y)
        if acc >= target:
            want = x
            break
    s = nprun(np.percentile, np.array(a), p, weights=np.array(w), method="inverted_cdf")
    return exact(want, s, note="numpy.percentile(weights, method='inverted_cdf') in exact arithmetic, with p the "
                               "decimal written, not its float64 value")


def run_two():
    f = "correlation"
    gen2(f, "Correlation", ref_corr)
    alias("Correlation", "Pearson")
    gen2(f, "Spearman", ref_spearman)
    gen2(f, "KendallTau", ref_kendall)
    f = "variance"
    gen2(f, "Covariance", ref_cov(1))
    gen2(f, "CovariancePopulation", ref_cov(0))
    f = "distances"
    gen2(f, "EuclideanDistance", ref_dist("euclidean"))
    gen2(f, "ManhattanDistance", ref_dist("cityblock"))
    gen2(f, "ChebyshevDistance", ref_dist("chebyshev"))
    for p in [1.0, 2.0, 3.0, 0.5, 1.5, 100.0, 2000.0, 1e6, INF, 0.0, -1.0, NAN]:
        for name, (a, b) in PAIRS.items():
            add(f, "MinkowskiDistance", f"{name}_p{p:g}", [a, b, p], ref_minkowski(a, b, p))
    f = "weighted"
    weights = {
        "ordinary": ([1.0, 2.0, 3.0, 4.0], [0.1, 0.2, 0.3, 0.4]),
        "integer_weights": ([10.0, 20.0, 30.0], [3.0, 1.0, 1.0]),
        "zero_weight": ([1.0, 2.0, 100.0], [1.0, 1.0, 0.0]),
        "all_zero_weights": ([1.0, 2.0], [0.0, 0.0]),
        "negative_weight": ([1.0, 2.0], [1.0, -1.0]),
        "empty": ([], []),
        "size_mismatch": ([1.0, 2.0], [1.0]),
        "nan_data": ([1.0, NAN], [1.0, 1.0]),
        "nan_weight": ([1.0, 2.0], [1.0, NAN]),
        "inf_data": ([1.0, INF], [1.0, 1.0]),
        "inf_weight_one_value": ([1.0, 2.0, 3.0], [1.0, INF, 1.0]),
        "inf_weights_two_values": ([1.0, 2.0, 3.0], [INF, 1.0, INF]),
        "near_max_data": ([1.7e308, 1.79e308], [1.0, 3.0]),
        "near_max_weights": ([1.0, 2.0, 3.0], [1e308, 1.5e308, 1.7e308]),
        "subnormal_weights": ([1.0, 2.0, 3.0], [5e-324, 1e-323, 5e-324]),
        "subnormal_data": ([5e-324, 1e-323], [MAX, MAX]),
        "max_weights_signs": ([MAX, -MAX], [MAX, MAX]),
        "normal200": (NORMAL200, [abs(v) for v in NORMAL200B]),
    }
    for name, (a, w) in weights.items():
        add(f, "WeightedMean", name, [a, w], ref_wmean(a, w))
        for p in [10.0, 50.0, 75.0, 100.0, 0.0, 101.0, NAN]:
            add(f, "PercentileWeighted", f"{name}_p{p:g}", [a, w, p], ref_pweighted(a, w, p))

    f = "interp"
    cases = {
        "ordinary": ([0.5, 1.0, 2.5, 3.0, -1.0, 9.0], [1.0, 2.0, 3.0], [10.0, 20.0, 40.0]),
        "nan_x": ([NAN, 1.5], [1.0, 2.0], [0.0, 1.0]),
        "inf_x": ([-INF, INF], [1.0, 2.0], [0.0, 1.0]),
        "empty_x": ([], [1.0, 2.0], [0.0, 1.0]),
        "empty_xp": ([1.0], [], []),
        "size_mismatch": ([1.0], [1.0, 2.0], [1.0]),
        "unsorted_xp": ([1.5], [2.0, 1.0], [0.0, 1.0]),
        "repeated_xp": ([1.5], [1.0, 1.0, 2.0], [0.0, 1.0, 2.0]),
        "nan_xp": ([1.5], [1.0, NAN], [0.0, 1.0]),
        "nan_fp": ([1.5, 0.5], [1.0, 2.0], [NAN, 1.0]),
        "single_point": ([0.0, 1.0, 2.0], [1.0], [5.0]),
        "near_max": ([0.0, 0.5, 1.0], [0.0, 1.0], [-MAX, MAX]),
        "subnormal": ([1e-323, 2e-323], [5e-324, 4e-323], [0.0, 1.0]),
        "huge_xp": ([0.0], [-MAX, MAX], [0.0, 1.0]),
    }
    for name, (x, xp, fp) in cases.items():
        add(f, "Interp", name, [x, xp, fp], ref_interp(x, xp, fp))


def ref_interp(x, xp, fp):
    if not x or not xp:
        return EMPTY
    if len(xp) != len(fp):
        return Err("ErrSize", "xp and fp must be the same length")
    if has_nan(xp) or any(not (b > a) for a, b in zip(xp, xp[1:])):
        return Err("ErrBounds", "numpy.interp silently returns nonsense when xp is not strictly increasing")
    s = nprun(np.interp, np.array(x), np.array(xp), np.array(fp))
    if not finite(x, xp, fp):
        return Val(s, "numpy.interp")
    out = []
    for v in x:
        if v <= xp[0]:
            out.append(fp[0])
        elif v >= xp[-1]:
            out.append(fp[-1])
        else:
            i = max(i for i in range(len(xp)) if xp[i] <= v)
            if xp[i] == v:
                out.append(fp[i])
                continue
            t = (q(v) - q(xp[i])) / (q(xp[i + 1]) - q(xp[i]))
            out.append(rnd(q(fp[i]) + t * (q(fp[i + 1]) - q(fp[i]))))
    return exact(out, s)


# ---------------------------------------------------------------------------
# Regression, tests, distributions, misc


def ref_linreg(s):
    if not s:
        return EMPTY
    x = [c[0] for c in s]
    y = [c[1] for c in s]
    xs = np.array(x)
    if not finite(x, y):
        return conv({"X": x, "Y": [NAN] * len(x)}, "a NaN or infinite coordinate makes every fitted value NaN; numpy.polyfit raises")
    mx, my = qmean(x), qmean(y)
    sxx = sum((q(v) - mx) ** 2 for v in x)
    if sxx == 0:
        return Err("ErrBounds", "a vertical line has no least-squares fit; numpy.polyfit warns and returns garbage")
    b = sum((q(u) - mx) * (q(v) - my) for u, v in zip(x, y)) / sxx
    fit = [rnd(my + b * (q(u) - mx)) for u in x]
    with warnings.catch_warnings():
        warnings.simplefilter("ignore")
        try:
            bb, aa = np.polyfit(xs, np.array(y), 1)
            sc = nprun(lambda: aa + bb * xs)
        except Exception:
            sc = [NAN] * len(x)
    return exact({"X": x, "Y": fit}, {"X": x, "Y": sc})


def ref_expreg(s):
    if not s:
        return EMPTY
    x = [c[0] for c in s]
    y = [c[1] for c in s]
    if any(v <= 0 for v in y):
        return Err("ErrYCoord", "log(y) needs y > 0")
    note = "least squares of log(y) on x weighted by y (numpy.polyfit(x, log(y), 1, w=sqrt(y)))"
    if not finite(x, y):
        return conv({"X": x, "Y": [NAN] * len(x)}, "a NaN or infinite coordinate makes every fitted value NaN; numpy.polyfit raises")
    W = [q(v) for v in y]
    sw = sum(W)
    ly = [mpmath.log(mp(v)) for v in y]
    mx = mp(sum(w * q(u) for w, u in zip(W, x)) / sw)
    mly = mpmath.fsum(mp(w) * l for w, l in zip(W, ly)) / mp(sw)
    sxx = mpmath.fsum(mp(w) * (mp(u) - mx) ** 2 for w, u in zip(W, x))
    if sxx == 0:
        return Err("ErrBounds", "a vertical line has no least-squares fit")
    b = mpmath.fsum(mp(w) * (mp(u) - mx) * (l - mly) for w, u, l in zip(W, x, ly)) / sxx
    fit = [rnd(mpmath.exp(mly + b * (mp(u) - mx))) for u in x]
    with warnings.catch_warnings():
        warnings.simplefilter("ignore")
        try:
            bb, aa = np.polyfit(np.array(x), np.log(np.array(y)), 1, w=np.sqrt(np.array(y)))
            sc = nprun(lambda: np.exp(aa + bb * np.array(x)))
        except Exception:
            sc = [NAN] * len(x)
    return exact({"X": x, "Y": fit}, {"X": x, "Y": sc}, "mpmath", note)


def ref_logreg(s):
    if not s:
        return EMPTY
    x = [c[0] for c in s]
    y = [c[1] for c in s]
    if any(not (v > 0) for v in x):
        return Err("ErrBounds", "log(x) needs x > 0")
    note = "least squares of y on log(x) (numpy.polyfit(log(x), y, 1))"
    if not finite(x, y):
        return conv({"X": x, "Y": [NAN] * len(x)}, "a NaN or infinite coordinate makes every fitted value NaN; numpy.polyfit raises")
    lx = [mpmath.log(mp(v)) for v in x]
    mlx = mpmath.fsum(lx) / len(x)
    my = mp(qmean(y))
    sxx = mpmath.fsum((l - mlx) ** 2 for l in lx)
    if sxx == 0:
        return Err("ErrBounds", "a vertical line has no least-squares fit")
    b = mpmath.fsum((l - mlx) * (mp(v) - my) for l, v in zip(lx, y)) / sxx
    fit = [rnd(my + b * (l - mlx)) for l in lx]
    with warnings.catch_warnings():
        warnings.simplefilter("ignore")
        try:
            bb, aa = np.polyfit(np.log(np.array(x)), np.array(y), 1)
            sc = nprun(lambda: aa + bb * np.log(np.array(x)))
        except Exception:
            sc = [NAN] * len(x)
    v = exact({"X": x, "Y": fit}, {"X": x, "Y": sc}, "mpmath", note)
    spread = max(x) / min(x) - 1
    if spread < 1e-6:
        # One ulp of x moves log(x) - log(x0) by about 2^-52 / spread relative.
        v.abs = 1e-8
        v.note += "; x spans a relative range of %.0e, so one ulp of x moves the fit by about %.0e" % (spread, 2.2e-16 / spread)
    return v


SERIES = {
    "ordinary": [[1.0, 2.3], [2.0, 3.1], [3.0, 4.8], [4.0, 5.6], [5.0, 6.3]],
    "growth": [[0.0, 1.0], [1.0, 2.9], [2.0, 7.5], [3.0, 19.8], [4.0, 55.0]],
    "single": [[1.0, 2.0]],
    "vertical": [[2.0, 1.0], [2.0, 3.0]],
    "empty": [],
    "negative_y": [[1.0, -1.0], [2.0, 2.0]],
    "zero_x": [[0.0, 1.0], [1.0, 2.0]],
    "nan_y": [[1.0, NAN], [2.0, 2.0], [3.0, 3.0]],
    "inf_x": [[1.0, 1.0], [INF, 2.0], [3.0, 3.0]],
    "subnormal_y": [[1.0, 5e-324], [2.0, 1e-320], [3.0, 1e-310]],
    "subnormal_x": [[5e-324, 1.0], [1e-320, 2.0], [1e-310, 3.0]],
    "near_max_y": [[1.0, 1e308], [2.0, 1.3e308], [3.0, 1.7e308]],
    "near_max_x": [[1e308, 1.0], [1.3e308, 2.0], [1.7e308, 3.0]],
    "offset_x": [[1e9 + 1, 1.0], [1e9 + 2, 2.5], [1e9 + 3, 2.9], [1e9 + 4, 4.2]],
}


def ref_ttest(a, b, mu):
    if not a:
        return Err("ErrEmptyInput", "no data", want={"t": NAN, "p": NAN})
    if b:
        if len(a) + len(b) < 3:
            return Err("ErrBounds", "fewer than three values leave no degrees of freedom", want={"t": NAN, "p": NAN})
        r = st.ttest_ind(a, b)
        s = {"t": fl(r.statistic), "p": fl(r.pvalue)}
        if not finite(a, b):
            return Val(s, "scipy.stats.ttest_ind")
        n1, n2 = len(a), len(b)
        m1, m2 = qmean(a), qmean(b)
        ss = sum((q(v) - m1) ** 2 for v in a) + sum((q(v) - m2) ** 2 for v in b)
        df = n1 + n2 - 2
        if ss == 0:
            if m1 == m2:
                return conv({"t": 0.0, "p": 1.0}, "equal means with zero variance: t=0, p=1; scipy returns NaN")
            return Err("ErrBounds", "different means with zero variance: t is infinite; scipy returns ±Inf, p=0", want={"t": NAN, "p": NAN})
        se = mpmath.sqrt(mp(ss) / df * (mpmath.mpf(1) / n1 + mpmath.mpf(1) / n2))
        t = mp(m1 - m2) / se
    else:
        if len(a) < 2:
            return Err("ErrBounds", "one value leaves no degrees of freedom", want={"t": NAN, "p": NAN})
        r = st.ttest_1samp(a, mu)
        s = {"t": fl(r.statistic), "p": fl(r.pvalue)}
        if not finite(a, mu):
            return Val(s, "scipy.stats.ttest_1samp")
        n = len(a)
        m = qmean(a)
        ss = sum((q(v) - m) ** 2 for v in a)
        df = n - 1
        if ss == 0:
            if m == q(mu):
                return conv({"t": 0.0, "p": 1.0}, "data equal to the mean with zero variance: t=0, p=1; scipy returns NaN")
            return Err("ErrBounds", "zero variance with a different mean: t is infinite; scipy returns ±Inf, p=0", want={"t": NAN, "p": NAN})
        t = mp(m - q(mu)) / mpmath.sqrt(mp(ss) / df / n)
    p = 2 * t_sf(abs(t), df)
    return exact({"t": rnd(t), "p": rnd(p)}, s, "mpmath", "two-sided p from the Student t distribution in mpmath")


def t_sf(t, df):
    """Student t survival function in mpmath (regularized incomplete beta)."""
    t, df = mpmath.mpf(t), mpmath.mpf(df)
    # The beta series is slow for huge df and t; there the tail is far below
    # the smallest subnormal, which an upper bound on the tail shows.
    logpdf = (mpmath.loggamma((df + 1) / 2) - mpmath.loggamma(df / 2) - mpmath.log(df * mpmath.pi) / 2
              - (df + 1) / 2 * mpmath.log1p(t * t / df))
    if t > 1 and logpdf + mpmath.log(t + df) < -800:
        return mpmath.mpf(0)
    x = df / (df + t * t)
    return mpmath.betainc(df / 2, mpmath.mpf(1) / 2, 0, x, regularized=True) / 2


def ref_ztest(a, b, mu, sigma):
    if not a:
        return Err("ErrEmptyInput", "no data", want={"z": NAN, "p": NAN})
    if math.isnan(sigma):
        return conv({"z": NAN, "p": NAN}, "a NaN standard deviation propagates to z and p")
    if sigma <= 0:
        return Err("ErrBounds", "the population standard deviation must be positive", want={"z": NAN, "p": NAN})
    if not finite(a, b or [], mu, sigma):
        if b:
            z = (np.mean(a) - np.mean(b)) / (sigma * np.sqrt(1 / len(a) + 1 / len(b)))
        else:
            z = (np.mean(a) - mu) / (sigma / np.sqrt(len(a)))
        return Val({"z": fl(z), "p": fl(2 * st.norm.sf(abs(z)))}, "scipy.stats.norm")
    if b:
        z = mp(qmean(a) - qmean(b)) / (mp(sigma) * mpmath.sqrt(mpmath.mpf(1) / len(a) + mpmath.mpf(1) / len(b)))
    else:
        z = mp(qmean(a) - q(mu)) / (mp(sigma) / mpmath.sqrt(len(a)))
    p = mpmath.erfc(abs(z) / mpmath.sqrt(2))
    return Val({"z": rnd(z), "p": rnd(p)}, "mpmath", "two-sided p = erfc(|z|/sqrt(2)) in mpmath")


def run_misc():
    f = "regression"
    for name, s in SERIES.items():
        add(f, "LinearRegression", name, [s], ref_linreg(s))
        add(f, "ExponentialRegression", name, [s], ref_expreg(s))
        add(f, "LogarithmicRegression", name, [s], ref_logreg(s))
    alias("LinearRegression", "LinReg")
    alias("ExponentialRegression", "ExpReg")
    alias("LogarithmicRegression", "LogReg")

    f = "ttest"
    big = [float(v) for v in np.round(rng.normal(0.02, 1, 3000), 6)]
    cases = [
        ("one_sample", DATA["ordinary"], None, 3.0),
        ("one_sample_far", DATA["ordinary"], None, -100.0),
        ("one_sample_tiny_t", [1.0, 2.0, 3.0, 4.0], None, 2.5 - 1e-12),
        ("one_sample_huge_t", [1.0, 1.0 + 1e-9, 1.0 + 2e-9], None, -1e6),
        ("one_sample_pair", [1.0, 4.0], None, 0.0),
        ("one_sample_single", [1.0], None, 0.0),
        ("one_sample_constant_equal", [2.0, 2.0, 2.0], None, 2.0),
        ("one_sample_constant_diff", [2.0, 2.0, 2.0], None, 1.0),
        ("one_sample_nan", [1.0, NAN, 3.0], None, 1.0),
        ("one_sample_inf", [1.0, INF, 3.0], None, 1.0),
        ("one_sample_subnormal", [5e-324, 1e-323, 4e-323, 2e-322], None, 0.0),
        ("one_sample_near_max", [1.7e308, 1.79e308, 1.6e308], None, 0.0),
        ("one_sample_large_n", big, None, 0.0),
        ("one_sample_normal200", NORMAL200, None, 51.0),
        ("empty", [], None, 0.0),
        ("two_sample", DATA["ordinary"], DATA["ordinary_even"], 0.0),
        ("two_sample_unequal_n", [1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0], [3.5, 4.5, 9.0], 0.0),
        ("two_sample_single_each_side", [1.0], [2.0, 3.0], 0.0),
        ("two_sample_two_values", [1.0], [2.0], 0.0),
        ("two_sample_constant_equal", [2.0, 2.0], [2.0, 2.0, 2.0], 0.0),
        ("two_sample_constant_diff", [2.0, 2.0], [3.0, 3.0], 0.0),
        ("two_sample_nan", [1.0, NAN, 3.0], [1.0, 2.0], 0.0),
        ("two_sample_subnormal", [5e-324, 1e-323, 4e-323], [2e-322, 3e-322, 1e-322], 0.0),
        ("two_sample_far", [1.0, 1.1, 1.2, 0.9], [50.0, 50.1, 49.9, 50.2], 0.0),
        ("two_sample_large_n", big, NORMAL200, 0.0),
    ]
    for name, a, b, mu in cases:
        add(f, "TTest", name, [a, b, mu], ref_ttest(a, b, mu))
    zcases = [
        ("one_sample", DATA["ordinary"], None, 3.0, 2.0),
        ("one_sample_far", DATA["ordinary"], None, -100.0, 1.0),
        ("two_sample", DATA["ordinary"], DATA["ordinary_even"], 0.0, 2.5),
        ("zero_sigma", DATA["ordinary"], None, 3.0, 0.0),
        ("negative_sigma", DATA["ordinary"], None, 3.0, -1.0),
        ("nan_sigma", DATA["ordinary"], None, 3.0, NAN),
        ("two_sample_zero_sigma", DATA["ordinary"], DATA["ordinary_even"], 0.0, 0.0),
        ("empty", [], None, 0.0, 1.0),
        ("nan_data", [1.0, NAN], None, 0.0, 1.0),
        ("inf_data", [1.0, INF], None, 0.0, 1.0),
        ("huge_z", [10.0, 10.0, 10.0], None, 0.0, 0.01),
        ("tiny_z", [1.0, 2.0, 3.0], None, 2.0 - 1e-12, 1.0),
    ]
    for name, a, b, mu, sigma in zcases:
        add(f, "ZTest", name, [a, b, mu, sigma], ref_ztest(a, b, mu, sigma))
    # tSf (unexported) is the Student t survival function behind TTest. It is
    # the only place to test fractional and huge degrees of freedom.
    for t in [0.0, 1e-8, 0.5, 1.0, 2.0, 5.0, 30.0, 1e3, 1e8]:
        for df in [0.5, 1.0, 1.5, 2.0, 2.5, 7.0, 30.0, 1e3, 1e6, 1e10]:
            v = t_sf(t, df)
            s = fl(st.t.sf(t, df))
            add(f, "tSf", f"t{t:g}_df{df:g}", [t, df], exact(rnd(v), s, "mpmath"))

    f = "norm"
    for x, loc, scale in [(0.0, 0.0, 1.0), (1.0, 0.0, 1.0), (-1.5, 2.0, 3.0), (5.0, 0.0, 1.0), (-5.0, 0.0, 1.0),
                          (10.0, 0.0, 1.0), (-10.0, 0.0, 1.0), (-38.0, 0.0, 1.0), (38.0, 0.0, 1.0),
                          (-40.0, 0.0, 1.0), (40.0, 0.0, 1.0), (-1e3, 0.0, 1.0), (1e-300, 0.0, 1.0),
                          (1e-310, 0.0, 1e-310), (3e-310, 1e-310, 1e-310), (1e308, 0.0, 1e308), (0.0, 0.0, 1e-320),
                          (1.0, 0.0, 1e300), (INF, 0.0, 1.0), (-INF, 0.0, 1.0), (NAN, 0.0, 1.0),
                          (0.0, 0.0, 0.0), (1.0, 0.0, 0.0), (1.0, 0.0, -1.0)]:
        add_norm_x(f, x, loc, scale)
    for p, loc, scale in [(0.5, 0.0, 1.0), (0.975, 0.0, 1.0), (0.025, 0.0, 1.0), (0.01, 0.0, 1.0), (0.3, 2.0, 3.0),
                          (0.02425, 0.0, 1.0), (0.97575, 0.0, 1.0), (1e-10, 0.0, 1.0), (1 - 1e-10, 0.0, 1.0),
                          (1e-300, 0.0, 1.0), (1e-310, 0.0, 1.0), (5e-324, 0.0, 1.0), (MIN_NORMAL, 0.0, 1.0),
                          (0.9999999999999999, 0.0, 1.0), (0.0, 0.0, 1.0), (1.0, 0.0, 1.0), (-0.1, 0.0, 1.0),
                          (1.1, 0.0, 1.0), (NAN, 0.0, 1.0), (0.75, 1e300, 1e300), (0.3, 0.0, 0.0),
                          (0.3, 0.0, -1.0)]:
        add_norm_p(f, p, loc, scale)
    for loc, scale in [(0.0, 1.0), (2.0, 3.0), (-1e300, 1e-300), (0.0, 1e308), (0.0, 1e-320), (0.0, 1e-300),
                       (0.0, 0.0), (0.0, -1.0), (NAN, 1.0), (0.0, INF)]:
        add_norm_ls(f, loc, scale)
    for n in [0, 1, 2, 3, 4, 5, 8, 15, -1]:
        for loc, scale in [(0.0, 1.0), (2.0, 3.0), (-1.5, 0.5), (1e100, 1e100), (0.0, 1e200), (3.0, 0.0)]:
            add(f, "NormMoment", f"n{n}_loc{loc:g}_scale{scale:g}", [n, loc, scale], ref_norm_moment(n, loc, scale))
    for name in ["ordinary", "normal200", "single", "pair", "near_max_signs", "subnormal", "nan", "pos_inf"]:
        x = DATA[name]
        s = nprun(lambda: list(st.norm.fit(np.array(x))))
        if finite(x):
            m = qmean(x)
            want = [rnd(m), rnd(mpmath.sqrt(mp(qmoment(x, 2))))]
            add(f, "NormFit", name, [x], exact(want, s, "mpmath"))
        else:
            add(f, "NormFit", name, [x], Val(nprun(lambda: [np.mean(x), np.std(x)]), "numpy.mean, numpy.std (scipy.stats.norm.fit rejects non-finite data)"))
    add(f, "NormFit", "empty", [[]], conv([NAN, NAN], "no error return: the mean and deviation of no data are NaN; scipy raises"))
    for alpha in [0.95, 0.5, 0.99, 0.0, 1.0, 1e-10]:
        for loc, scale in [(0.0, 1.0), (2.0, 3.0)]:
            add(f, "NormInterval", f"a{alpha:g}_loc{loc:g}_scale{scale:g}", [alpha, loc, scale],
                ref_norm_interval(alpha, loc, scale))
    for mom in ["mvsk", "m", "v", "sk", "km", ""]:
        for loc, scale in [(0.0, 1.0), (2.0, 3.0), (1.0, 1e200)]:
            want = []
            for c in "mvsk":
                if c in mom:
                    want.append({"m": loc, "v": rnd(q(scale) ** 2), "s": 0.0, "k": 0.0}[c])
            sv = st.norm.stats(loc, scale, moments=mom) if mom else ()
            s = [fl(v) for v in np.atleast_1d(sv)] if mom else []
            add(f, "NormStats", f"{mom or 'none'}_loc{loc:g}_scale{scale:g}", [loc, scale, mom],
                exact(want, s, note="scipy.stats.norm.stats in the order m, v, s, k"))

    f = "geometric"
    for a, b, p in [(1, 1, 0.5), (1, 3, 0.5), (2, 5, 0.2), (3, 3, 0.9), (1, 10, 1e-10), (10, 20, 0.999999),
                    (1, 1000000, 1e-7), (1000000001, 1000000001, 1e-9), (1000000001, 2000000000, 1e-9),
                    (100, 200, 0.5), (1, 1, 0.0), (1, 5, 0.0), (2, 4, 1.0), (1, 1, 1.0),
                    (0, 3, 0.5), (3, 2, 0.5), (1, 3, -0.1), (1, 3, 1.1), (1, 3, NAN)]:
        add(f, "ProbGeom", f"a{a}_b{b}_p{p:g}", [a, b, p], ref_probgeom(a, b, p))
    for p in [0.5, 0.1, 1.0, 1e-300, 0.0, -0.1, 1.5, NAN]:
        add(f, "ExpGeom", f"p{p:g}", [p], ref_geom_mv(p, "mean"))
        add(f, "VarGeom", f"p{p:g}", [p], ref_geom_mv(p, "var"))

    f = "misc"
    for x, places in [(1.2345, 2), (2.5, 0), (-2.5, 0), (1234.5678, -2), (0.125, 2), (1.005, 2), (NAN, 2),
                      (INF, 1), (-INF, 0), (1e300, 2), (5e-324, 2), (123.456, 400), (123.456, -400), (0.0, 3),
                      (1e10, 300), (4503599627370497.0, 0), (0.49999999999999994, 0), (-0.0, 1), (1.5, 20)]:
        add(f, "Round", f"{x:g}_{places}", [x, places], ref_round(x, places))
    for n, r in [(5, 2), (10, 0), (10, 10), (52, 5), (60, 30), (66, 33), (67, 33), (68, 34), (100, 50),
                 (1000, 3), (5, 6), (5, -1), (0, 0), (-1, 0), (1 << 62, 1)]:
        add(f, "Ncr", f"n{n}_r{r}", [n, r], ref_ncr(n, r))

    f = "describe"
    for name in ["ordinary", "ties", "single", "empty", "nan", "pos_inf", "near_max_signs"]:
        for allow in [False, True]:
            for pname, pct in [("none", None), ("quartiles", [25.0, 50.0, 75.0]), ("invalid", [10.0, -5.0, 200.0])]:
                nm = f"{name}_allow{allow}_{pname}"
                add(f, "Describe", nm, [DATA[name], allow, pct], ref_describe(DATA[name], allow, pct, "Percentile"))
                if pct is not None:
                    add(f, "DescribePercentileFunc", nm + "_nearest", [DATA[name], allow, pct, "PercentileNearestRank"],
                        ref_describe(DATA[name], allow, pct, "PercentileNearestRank"))

    f = "random"
    for name in ["ordinary", "single", "empty"]:
        x = DATA[name]
        for k, repl in [(0, False), (2, False), (5, False), (6, False), (-1, False), (7, True), (-1, True), (0, True)]:
            add(f, "Sample", f"{name}_k{k}_{'repl' if repl else 'norepl'}", [x, k, repl], ref_sample(x, k, repl))
        for k in [0, 2, 5, 6, -1]:
            add(f, "StableSample", f"{name}_k{k}", [x, k], ref_sample(x, k, False, stable=True))
    for fn in ["NormSample", "NormBoxMullerRvs", "NormPpfRvs"]:
        for size in [0, 1, 2, 7]:
            add(f, fn, f"size{size}", [0.0, 1.0, size], Val({"len": size}, "convention",
                                                                 "random draws: only the length is checked"))


def ref_sample(x, k, repl, stable=False):
    if not x:
        return EMPTY
    if k < 0:
        return Err("ErrBounds", "a negative sample size")
    if not repl and k > len(x):
        return Err("ErrBounds", "cannot draw more values than the input has without replacement")
    return Val({"len": k}, "convention", "random draws: only the length and membership are checked")


def norm_mp(x, loc, scale):
    return (mp(x) - mp(loc)) / mp(scale)


def mp_log_ndtr(z):
    """log Phi(z) in mpmath, using erfc and log1p so both tails keep full precision."""
    if z > 0:
        return mpmath.log1p(-mpmath.erfc(z / mpmath.sqrt(2)) / 2)
    return mpmath.log(mpmath.erfc(-z / mpmath.sqrt(2)) / 2)


def add_norm_x(f, x, loc, scale):
    tag = f"x{x:g}_loc{loc:g}_scale{scale:g}"
    nd = st.norm(loc, scale)
    fns = {
        "NormPdf": (nd.pdf, lambda z: mpmath.npdf(z) / mp(scale)),
        "NormLogPdf": (nd.logpdf, lambda z: -z * z / 2 - mpmath.log(mp(scale)) - mpmath.log(2 * mpmath.pi) / 2),
        "NormCdf": (nd.cdf, lambda z: mpmath.erfc(-z / mpmath.sqrt(2)) / 2),
        "NormLogCdf": (nd.logcdf, mp_log_ndtr),
        "NormSf": (nd.sf, lambda z: mpmath.erfc(z / mpmath.sqrt(2)) / 2),
        "NormLogSf": (nd.logsf, lambda z: mp_log_ndtr(-z)),
    }
    for fn, (sfn, mfn) in fns.items():
        s = nprun(sfn, x)
        if scale == 0 and x != loc and fn not in ("NormPdf", "NormLogPdf"):
            below = x < loc
            lim = {"NormCdf": 0.0 if below else 1.0, "NormSf": 1.0 if below else 0.0,
                   "NormLogCdf": -INF if below else 0.0, "NormLogSf": 0.0 if below else -INF}[fn]
            add(f, fn, tag, [x, loc, scale], conv(lim, "a zero scale is a point mass at loc, so the "
                                                       "result is the step-function limit; scipy returns NaN"))
            continue
        if not (scale > 0):
            add(f, fn, tag, [x, loc, scale], Val(s, "scipy.stats.norm", "the scale must be positive"))
            continue
        if not finite(x, loc, scale):
            add(f, fn, tag, [x, loc, scale], Val(s, "scipy.stats.norm"))
            continue
        z = norm_mp(x, loc, scale)
        v = exact(rnd(mfn(z)), s, "mpmath")
        zf = float(z)
        if fn != "NormLogPdf" and abs(zf) > 4:
            # In the tails the relative condition number is about z^2: one
            # ulp of x moves the result by z^2 * 2^-53 relative.
            v.rel = 4 * zf * zf * 2.0 ** -53
            v.note = "rel allows 4 ulps of x times the condition number z^2"
        add(f, fn, tag, [x, loc, scale], v)


def add_norm_p(f, p, loc, scale):
    tag = f"p{p!r}_loc{loc:g}_scale{scale:g}"
    for fn in ["NormPpf", "NormIsf"]:
        sfn = st.norm(loc, scale).ppf if fn == "NormPpf" else st.norm(loc, scale).isf
        s = nprun(sfn, p)
        if scale == 0 and 0 < p < 1:
            add(f, fn, tag, [p, loc, scale], conv(loc, "a zero scale is a point mass at loc; scipy returns NaN"))
            continue
        if math.isnan(p) or p < 0 or p > 1 or p == 0 or p == 1 or scale < 0:
            add(f, fn, tag, [p, loc, scale], Val(s, "scipy.stats.norm"))
            continue
        pp = mp(p)
        z = mpmath.sqrt(2) * mpmath.erfinv(2 * pp - 1) if fn == "NormPpf" else -mpmath.sqrt(2) * mpmath.erfinv(2 * pp - 1)
        if p < 1e-100:
            # erfinv near -1 loses precision; solve erfc(-z/sqrt2)/2 = p instead.
            z0 = -mpmath.sqrt(-2 * mpmath.log(pp))
            z = mpmath.findroot(lambda t: mpmath.log(mpmath.erfc(-t / mpmath.sqrt(2)) / 2) - mpmath.log(pp), z0)
            if fn == "NormIsf":
                z = -z
        add(f, fn, tag, [p, loc, scale], loc_scale(exact(rnd(mp(loc) + mp(scale) * z), s, "mpmath"), loc))


def add_norm_ls(f, loc, scale):
    tag = f"loc{loc:g}_scale{scale:g}"
    nd = st.norm(loc, scale)
    vals = {
        "NormMean": (nd.mean(), lambda: mp(loc)),
        "NormMedian": (nd.median(), lambda: mp(loc)),
        "NormVar": (nd.var(), lambda: mp(scale) ** 2),
        "NormStd": (nd.std(), lambda: mp(scale)),
        "NormEntropy": (nd.entropy(), lambda: mpmath.log(mp(scale)) + mpmath.log(2 * mpmath.pi * mpmath.e) / 2),
    }
    for fn, (s, m) in vals.items():
        s = fl(s)
        if not (scale > 0) or not finite(loc, scale):
            if fn in ("NormMean", "NormMedian"):
                add(f, fn, tag, [loc, scale], conv(loc, "returns loc without checking scale; scipy returns NaN for scale <= 0"))
            elif fn == "NormVar":
                add(f, fn, tag, [loc, scale], conv(scale * scale, "returns scale squared without checking scale; scipy returns NaN for scale <= 0"))
            elif fn == "NormStd":
                add(f, fn, tag, [loc, scale], conv(scale, "returns scale without checking it; scipy returns NaN for scale <= 0"))
            elif scale == 0:
                add(f, fn, tag, [loc, scale], conv(-INF, "log(0) for a point mass; scipy returns NaN"))
            elif math.isinf(scale) or math.isnan(loc):
                add(f, fn, tag, [loc, scale], conv(rnd(mpmath.log(mp(scale)) + mpmath.log(2 * mpmath.pi * mpmath.e) / 2),
                                                   "the entropy depends only on scale; scipy returns NaN for these parameters"))
            else:
                add(f, fn, tag, [loc, scale], Val(s, "scipy.stats.norm"))
            continue
        add(f, fn, tag, [loc, scale], exact(rnd(m()), s, "mpmath"))


def ref_norm_moment(n, loc, scale):
    if n < 0:
        return conv(0.0, "no error return: a negative order returns 0; scipy raises")
    s = fl(st.norm.moment(n, loc, scale)) if scale > 0 else NAN
    m = [mpmath.mpf(1), mp(loc)]
    for k in range(2, n + 1):
        m.append(mp(loc) * m[k - 1] + (k - 1) * mp(scale) ** 2 * m[k - 2])
    v = m[n] if n < len(m) else m[0]
    if scale == 0:
        return conv(rnd(mp(loc) ** n), "a zero scale is a point mass at loc, so E[X^n] = loc^n; scipy returns NaN")
    return exact(rnd(v), s, "mpmath")


def ref_norm_interval(alpha, loc, scale):
    s = fl(st.norm.interval(alpha, loc, scale))
    if alpha <= 0 or alpha >= 1:
        return Val(s, "scipy.stats.norm.interval")
    z = mpmath.sqrt(2) * mpmath.erfinv(mpmath.mpf(alpha))
    return loc_scale(exact([rnd(mp(loc) - mp(scale) * z), rnd(mp(loc) + mp(scale) * z)], s, "mpmath"), loc)


def loc_scale(v, loc):
    """Allow for the rounding of loc in loc + scale*z, which can cancel."""
    if loc != 0 and math.isfinite(loc):
        v.abs = 4 * math.ulp(abs(loc))
        v.note = ((v.note + "; ") if v.note else "") + "abs allows 4 ulps of loc, since loc + scale*z can cancel"
    return v


def ref_probgeom(a, b, p):
    if a > b or a < 1:
        return Err("ErrBounds", "the trial range must satisfy 1 <= a <= b", want=NAN)
    if math.isnan(p) or p < 0 or p > 1:
        return Err("ErrBounds", "p must be in [0, 1]", want=NAN)
    s = fl(st.geom.cdf(b, p) - st.geom.cdf(a - 1, p))
    if p == 0:
        return conv(0.0, "p = 0 never succeeds, so the probability is 0; scipy.stats.geom returns NaN")
    pq = mp(p)
    v = mpmath.power(1 - pq, a - 1) * (1 - mpmath.power(1 - pq, b - a + 1))
    return exact(rnd(v), s, "mpmath", "P(a <= X <= b) for the number of trials X; scipy.stats.geom.cdf(b) - cdf(a-1)")


def ref_geom_mv(p, which):
    if math.isnan(p):
        return Val(NAN, "scipy.stats.geom", "a NaN p is not rejected and gives NaN")
    if p < 0 or p > 1:
        return Err("ErrNegative", "p must be in [0, 1]; the error is ErrNegative for historical reasons", want=NAN)
    s = fl(st.geom.mean(p) if which == "mean" else st.geom.var(p))
    if p == 0:
        return conv(INF if which == "mean" else INF, "1/p and (1-p)/p^2 are +Inf at p = 0; scipy returns NaN")
    pq = q(p)
    v = 1 / pq if which == "mean" else (1 - pq) / pq ** 2
    return exact(rnd(v), s, "exact")


def ref_round(x, places):
    if math.isnan(x):
        return Err("ErrNaN", "numpy.round propagates NaN; we return an error", want=NAN)
    if not math.isfinite(x):
        return Val(x, "numpy.round")
    # Round the exact binary value of x half away from zero, like math.Round.
    ctx = decimal.Context(prec=2000, Emin=-5000, Emax=5000)
    d = decimal.Decimal(x).quantize(decimal.Decimal(1).scaleb(-places), rounding=decimal.ROUND_HALF_UP, context=ctx)
    want = float(d)
    s = fl(np.round(x, places))
    even = float(decimal.Decimal(x).quantize(decimal.Decimal(1).scaleb(-places), rounding=decimal.ROUND_HALF_EVEN, context=ctx))
    note = None
    if s != want and s == even:
        note = "rounds half away from zero like math.Round; numpy.round rounds half to even"
    return Val(want, "exact", note, scipy=s if s != want else None)


def ref_ncr(n, r):
    if r < 0 or r > n:
        return conv(0, "no selection exists; Ncr has no error return in v0.x")
    v = math.comb(n, r)
    if v > MAXINT:
        return conv(MAXINT, "saturates at math.MaxInt when the coefficient does not fit in an int (64-bit platforms)")
    return Val(v, "math.comb (scipy.special.comb(exact=True))")


def ref_describe(x, allow, pct, pfunc):
    if not x and not allow:
        return Err("ErrEmptyInput", "no data")
    d = {"Count": len(x)}
    for k, fn in [("Mean", ref_mean), ("Std", ref_std(0)), ("Max", ref_max), ("Min", ref_min), ("Range", ref_range)]:
        r = fn(x)
        d[k] = NAN if isinstance(r, Err) else r.want
    ps = []
    if pct is not None:
        for p in pct:
            r = ref_percentile(x, p) if pfunc == "Percentile" else ref_nearest_rank(x, p)
            if isinstance(r, Err):
                if allow:
                    ps.append([p, NAN])
            else:
                ps.append([p, r.want])
    d["Percentiles"] = ps
    d["AllowedNaN"] = allow
    return Val(d, "convention", "pandas describe() fields, with population std, from the references for Mean, "
               "StandardDeviationPopulation, Max, Min, Range and the percentile function; invalid percentiles are "
               "dropped unless allowNaN")


def dump(doc):
    """JSON with one row per line, so diffs and failures stay readable."""
    def j(v):
        return json.dumps(v, allow_nan=False, separators=(", ", ": "))
    out = ['{"generator": ' + j(doc["generator"]) + ",", ' "versions": ' + j(doc["versions"]) + ",", ' "functions": [']
    for i, fn in enumerate(doc["functions"]):
        head = {k: v for k, v in fn.items() if k != "rows"}
        out.append("  " + j(head)[:-1] + ', "rows": [')
        out.append(",\n".join("   " + j(r) for r in fn["rows"]))
        out.append("  ]}" + ("," if i + 1 < len(doc["functions"]) else ""))
    out.append(" ]")
    out.append("}")
    return "\n".join(out) + "\n"


def main():
    run_one_slice()
    run_slices()
    run_params()
    run_two()
    run_misc()
    os.makedirs(OUT, exist_ok=True)
    for old in os.listdir(OUT):
        if old.endswith(".json"):
            os.remove(os.path.join(OUT, old))
    total = 0
    for file, funcs in sorted(ROWS.items()):
        doc = {
            "generator": "scripts/gen_reference.py",
            "versions": {"python": sys.version.split()[0], "numpy": np.__version__, "scipy": scipy.__version__,
                         "mpmath": mpmath.__version__, "mpmath_dps": mpmath.mp.dps},
            "functions": [],
        }
        for func, rows in funcs.items():
            total += len(rows)
            entry = {"function": func}
            if func in ALIASES:
                entry["aliases"] = ALIASES[func]
            entry["rows"] = rows
            doc["functions"].append(entry)
        with open(os.path.join(OUT, file + ".json"), "w") as fh:
            fh.write(dump(doc))
    print(f"wrote {total} rows for {sum(len(v) for v in ROWS.values())} functions to {OUT}", file=sys.stderr)


if __name__ == "__main__":
    main()
