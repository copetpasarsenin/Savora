"""Offline dataset preparation for SavePlate ML #1 (food safety review classifier).

Downloads/loads IndoNLU SmSA (filtered to Indonesian culinary reviews),
Zenodo Indonesian F&B ABSA reviews, and any optional Kaggle CSVs placed in
`data/raw/kaggle/` (filtered to food/beverage categories when present), then exports:
  - data/processed/base_food_reviews.csv
  - data/curation/review_audit_queue.csv
"""

from __future__ import annotations

import html
import re
import urllib.request
from pathlib import Path

import pandas as pd

BASE_DIR = Path(__file__).resolve().parent
RAW_DIR = BASE_DIR / "data" / "raw"
PROCESSED_DIR = BASE_DIR / "data" / "processed"
CURATION_DIR = BASE_DIR / "data" / "curation"

INDONLU_FILES = {
    "train_preprocess.tsv": "https://raw.githubusercontent.com/IndoNLP/indonlu/master/dataset/smsa_doc-sentiment-prosa/train_preprocess.tsv",
    "valid_preprocess.tsv": "https://raw.githubusercontent.com/IndoNLP/indonlu/master/dataset/smsa_doc-sentiment-prosa/valid_preprocess.tsv",
    "test_preprocess.tsv": "https://raw.githubusercontent.com/IndoNLP/indonlu/master/dataset/smsa_doc-sentiment-prosa/test_preprocess.tsv",
}

ZENODO_FILES = {
    "Reviews_all_outlets_200.csv": "https://zenodo.org/api/records/19238471/files/Reviews_all_outlets_200.csv/content",
    "dataset_primer_reviews_Houma.csv": "https://zenodo.org/api/records/19238471/files/dataset_primer_reviews_Houma.csv/content",
}

FOOD_DOMAIN_RE = re.compile(
    r"\b(?:"
    r"makanan|makan|resto|restoran|warung|kafe|cafe|kopi|minuman|"
    r"menu|porsi|nasi|ayam|bakso|mie|soto|sate|roti|kue|goreng|"
    r"masakan|hidangan|gofood|grabfood|shopeefood|kuliner|daging|ikan|"
    r"sambal|es krim|dessert|bakery|lauk|sayur|bubur|martabak|pizza|"
    r"burger|ramen|sushi|geprek|rendang|pecel|gudeg|pempek|batagor|"
    r"telur|telor|susu|snack|cemilan"
    r")\b",
    re.IGNORECASE,
)

KAGGLE_FOOD_CATEGORY_RE = re.compile(
    r"makanan|minuman|food|beverage|kuliner|snack|sembako",
    re.IGNORECASE,
)

EDIBLE_MUSHROOM_RE = re.compile(
    r"\b(?:"
    r"jamur crispy|jamur krispi|sate jamur|sup jamur|tumis jamur|jamur tiram|"
    r"jamur enoki|jamur kancing|jamur kuping|saos jamur|saus jamur|krispi jamur|"
    r"jamur goreng|mie jamur|nasi jamur|bakso jamur"
    r")\b",
    re.IGNORECASE,
)

EXPIRY_CUES = {"expired", "kadaluarsa", "kadaluwarsa"}
POSITIVE_EXPIRY_RE = re.compile(
    r"\b(?:masih lama|lama banget|panjang|jauh|aman|202[6-9]|203\d)\b",
    re.IGNORECASE,
)
NEGATIVE_EXPIRY_RE = re.compile(
    r"\b(?:sudah expired|udah expired|sudah kadaluarsa|sudah kadaluwarsa|barang expired|hampir expired|dekat expired|mendekati expired)\b",
    re.IGNORECASE,
)

NEGATION_TOKENS = {
    "tidak", "tak", "gak", "ga", "nggak", "ngga", "enggak",
    "bukan", "belum", "tanpa", "anti", "nga", "gk", "tdk", "blm",
}

GAWAT_CUES = [
    "bau busuk", "sakit perut", "tidak layak",
    "basi", "busuk", "berjamur", "jamuran", "jamur",
    "berlendir", "lendir", "keracunan", "mual", "muntah",
    "diare", "mencret", "berulat", "ulat", "belatung",
    "kecoa", "lalat", "kadaluarsa", "kadaluwarsa", "expired", "beracun",
]
CONTEXT_GAWAT_CUES = {"jamur", "tidak layak", "lalat", "mual"}

WARNING_CUES = [
    "bau kurang sedap", "kurang segar", "tidak segar", "gak segar", "ga segar",
    "agak asam", "bau aneh", "bau sabun", "bau apek", "kemasan rusak",
    "porsi kurang", "porsi sedikit", "kurang hangat", "hampir basi",
    "kurang bersih", "kurang matang", "bau amis",
    "tengik", "apek", "kecut", "melempem", "gosong", "alot",
    "dingin", "keras", "bocor", "pecah", "rusak", "tumpah", "hancur",
    "remuk", "lembek", "kotor", "mentah", "amis", "hambar", "bau",
]
CONTEXT_WARNING_CUES = {
    "dingin", "keras", "bocor", "pecah", "rusak", "tumpah", "hancur",
    "remuk", "lembek", "kotor", "mentah", "amis", "hambar", "bau",
}


def _compile_cue_patterns(cues: list[str]) -> list[tuple[str, re.Pattern[str]]]:
    return [(cue, re.compile(rf"\b{re.escape(cue)}\b", re.IGNORECASE)) for cue in cues]


GAWAT_PATTERNS = _compile_cue_patterns(GAWAT_CUES)
WARNING_PATTERNS = _compile_cue_patterns(WARNING_CUES)


def normalize_text(text: str) -> str:
    unescaped = html.unescape(str(text or ""))
    return re.sub(r"\s+", " ", unescaped).strip()


def _parse_rating(original_label: str) -> float | None:
    val = str(original_label or "").strip().lower()
    if val.startswith("rating:"):
        val = val.split(":", 1)[1]
    try:
        return float(val)
    except ValueError:
        return None


def is_negative_original(original_label: str) -> bool:
    val = str(original_label or "").strip().lower()
    if val in {"negative", "neg", "0", "bad"}:
        return True
    rating = _parse_rating(val)
    return rating is not None and rating <= 2.0


def is_positive_original(original_label: str) -> bool:
    val = str(original_label or "").strip().lower()
    if val in {"positive", "pos"}:
        return True
    rating = _parse_rating(val)
    return rating is not None and rating >= 4.0


def _has_preceding_negation(text: str, match_start: int, window: int = 3) -> bool:
    prefix = text[:match_start]
    tokens = re.findall(r"[a-z0-9]+", prefix.lower())
    return any(tok in NEGATION_TOKENS for tok in tokens[-window:])


def prelabel_review(text: str, original_label: str = "") -> tuple[str, str, bool]:
    """Assign weak pre-label (AMAN/WARNING/GAWAT), cue_reason, and review flag."""
    cleaned = normalize_text(text)
    masked = EDIBLE_MUSHROOM_RE.sub(" ", cleaned)
    positive_orig = is_positive_original(original_label)
    negative_orig = is_negative_original(original_label)

    for cue, pattern in GAWAT_PATTERNS:
        target = masked if cue == "jamur" else cleaned
        match = pattern.search(target)
        if not match:
            continue
        if _has_preceding_negation(target, match.start()):
            fallback = "WARNING" if negative_orig else "AMAN"
            return fallback, f"negation_conflict:{cue}", True
        if cue in EXPIRY_CUES:
            if POSITIVE_EXPIRY_RE.search(cleaned) or (
                positive_orig and not NEGATIVE_EXPIRY_RE.search(cleaned)
            ):
                return "AMAN", "positive_safety_context:expired", False
        if cue in CONTEXT_GAWAT_CUES and positive_orig:
            continue
        return "GAWAT", f"gawat_cue:{cue}", True

    for cue, pattern in WARNING_PATTERNS:
        match = pattern.search(cleaned)
        if not match:
            continue
        if _has_preceding_negation(cleaned, match.start()):
            fallback = "WARNING" if negative_orig else "AMAN"
            return fallback, f"negation_conflict:{cue}", True
        if cue in CONTEXT_WARNING_CUES and positive_orig:
            continue
        return "WARNING", f"warning_cue:{cue}", False

    if negative_orig:
        return "WARNING", "negative_sentiment", False
    return "AMAN", "default_or_positive", False


def ensure_raw_files() -> None:
    indonlu_dir = RAW_DIR / "indonlu_smsa"
    zenodo_dir = RAW_DIR / "zenodo_fnb"
    kaggle_dir = RAW_DIR / "kaggle"
    indonlu_dir.mkdir(parents=True, exist_ok=True)
    zenodo_dir.mkdir(parents=True, exist_ok=True)
    kaggle_dir.mkdir(parents=True, exist_ok=True)

    for fname, url in INDONLU_FILES.items():
        dest = indonlu_dir / fname
        if not dest.exists() or dest.stat().st_size == 0:
            urllib.request.urlretrieve(url, dest)

    for fname, url in ZENODO_FILES.items():
        dest = zenodo_dir / fname
        if not dest.exists() or dest.stat().st_size == 0:
            urllib.request.urlretrieve(url, dest)


def load_indonlu_food() -> tuple[pd.DataFrame, int]:
    frames = []
    for fname in INDONLU_FILES:
        df = pd.read_csv(
            RAW_DIR / "indonlu_smsa" / fname,
            sep="\t",
            header=None,
            names=["text", "original_label"],
            dtype=str,
        )
        frames.append(df)
    all_df = pd.concat(frames, ignore_index=True)
    total_rows = len(all_df)
    all_df["text"] = all_df["text"].fillna("").map(normalize_text)
    food_df = all_df[all_df["text"].str.contains(FOOD_DOMAIN_RE, na=False)].copy()
    food_df["source"] = "indonlu_smsa"
    return food_df[["source", "original_label", "text"]], total_rows


def load_zenodo_fnb() -> tuple[pd.DataFrame, dict[str, int]]:
    frames = []
    counts: dict[str, int] = {}
    for fname in ZENODO_FILES:
        df = pd.read_csv(RAW_DIR / "zenodo_fnb" / fname, encoding="utf-8-sig")
        counts[fname] = len(df)
        out = pd.DataFrame({
            "source": f"zenodo:{fname}",
            "original_label": df["review_rating"].map(lambda r: f"rating:{r}"),
            "text": df["review_text"].fillna("").map(normalize_text),
        })
        frames.append(out)
    return pd.concat(frames, ignore_index=True), counts


def load_kaggle_csvs() -> tuple[pd.DataFrame, dict[str, int]]:
    kaggle_dir = RAW_DIR / "kaggle"
    frames = []
    counts: dict[str, int] = {}
    text_candidates = ("review_text", "review", "ulasan", "text", "comment", "content")
    rating_candidates = ("rating", "review_rating", "score", "star")
    label_candidates = ("sentiment_label", "label", "sentiment", "liked")
    category_candidates = ("product_category", "category")

    for path in sorted(kaggle_dir.glob("*.csv")):
        df = pd.read_csv(path, encoding="utf-8-sig")
        cols_lower = {c.lower(): c for c in df.columns}
        text_col = next((cols_lower[c] for c in text_candidates if c in cols_lower), None)
        if not text_col:
            continue

        cat_col = next((cols_lower[c] for c in category_candidates if c in cols_lower), None)
        if cat_col:
            df = df[df[cat_col].fillna("").astype(str).str.contains(KAGGLE_FOOD_CATEGORY_RE, na=False)].copy()

        rating_col = next((cols_lower[c] for c in rating_candidates if c in cols_lower), None)
        label_col = next((cols_lower[c] for c in label_candidates if c in cols_lower), None)
        if rating_col:
            labels = df[rating_col].map(lambda r: f"rating:{r}")
        elif label_col:
            labels = df[label_col].astype(str)
        else:
            labels = ""

        out = pd.DataFrame({
            "source": f"kaggle:{path.name}",
            "original_label": labels,
            "text": df[text_col].fillna("").map(normalize_text),
        })
        counts[path.name] = len(out)
        frames.append(out)

    if not frames:
        return pd.DataFrame(columns=["source", "original_label", "text"]), counts
    return pd.concat(frames, ignore_index=True), counts


def build_datasets() -> dict[str, object]:
    ensure_raw_files()
    PROCESSED_DIR.mkdir(parents=True, exist_ok=True)
    CURATION_DIR.mkdir(parents=True, exist_ok=True)

    indonlu_df, indonlu_total = load_indonlu_food()
    zenodo_df, zenodo_counts = load_zenodo_fnb()
    kaggle_df, kaggle_counts = load_kaggle_csvs()

    combined = pd.concat([indonlu_df, zenodo_df, kaggle_df], ignore_index=True)
    combined = combined[combined["text"].str.len() >= 10].copy()
    combined["dedup_key"] = combined["text"].str.lower()
    combined = combined.drop_duplicates(subset=["dedup_key"]).drop(columns=["dedup_key"]).reset_index(drop=True)

    labels = combined.apply(
        lambda row: prelabel_review(row["text"], row["original_label"]),
        axis=1,
        result_type="expand",
    )
    labels.columns = ["suggested_label", "cue_reason", "needs_human_review"]

    base_df = pd.concat([combined, labels], axis=1)
    base_df.insert(0, "id", [f"rev_{i + 1:05d}" for i in range(len(base_df))])

    base_path = PROCESSED_DIR / "base_food_reviews.csv"
    base_df.to_csv(base_path, index=False)

    gawat_q = base_df[base_df["suggested_label"] == "GAWAT"].copy()
    gawat_q["human_label"] = ""
    gawat_q["notes"] = ""
    gawat_audit_cols = ["id", "source", "original_label", "cue_reason", "text", "human_label", "notes"]
    gawat_audit_path = CURATION_DIR / "gawat_audit.csv"
    gawat_q[gawat_audit_cols].to_csv(gawat_audit_path, index=False, encoding="utf-8-sig")

    neg_q = base_df[base_df["cue_reason"].str.startswith("negation_conflict:")]
    pos_exp_pool = base_df[base_df["cue_reason"].str.startswith("positive_safety_context:")]
    warn_pool = base_df[(base_df["suggested_label"] == "WARNING") & (~base_df["cue_reason"].str.startswith("negation_conflict:"))]
    aman_pool = base_df[
        (base_df["suggested_label"] == "AMAN")
        & (~base_df["cue_reason"].str.startswith("negation_conflict:"))
        & (~base_df["cue_reason"].str.startswith("positive_safety_context:"))
    ]

    pos_exp_sample = pos_exp_pool.sample(n=min(40, len(pos_exp_pool)), random_state=42)
    warn_sample = warn_pool.sample(n=min(80, len(warn_pool)), random_state=42)
    aman_sample = aman_pool.sample(n=min(40, len(aman_pool)), random_state=42)

    audit_df = (
        pd.concat([gawat_q, neg_q, pos_exp_sample, warn_sample, aman_sample], ignore_index=True)
        .drop_duplicates(subset=["id"])
        .copy()
    )
    audit_df["human_label"] = ""
    audit_df["notes"] = ""
    audit_cols = ["id", "source", "original_label", "text", "suggested_label", "cue_reason", "human_label", "notes"]
    audit_path = CURATION_DIR / "review_audit_queue.csv"
    audit_df[audit_cols].to_csv(audit_path, index=False)

    return {
        "indonlu_total": indonlu_total,
        "indonlu_food": len(indonlu_df),
        "zenodo_counts": zenodo_counts,
        "kaggle_counts": kaggle_counts,
        "dedup_total": len(base_df),
        "label_counts": base_df["suggested_label"].value_counts().to_dict(),
        "negation_conflicts": int(base_df["cue_reason"].str.startswith("negation_conflict:").sum()),
        "positive_safety_contexts": int(base_df["cue_reason"].str.startswith("positive_safety_context:").sum()),
        "audit_rows": len(audit_df),
        "gawat_audit_rows": len(gawat_q),
        "base_path": str(base_path),
        "audit_path": str(audit_path),
        "gawat_audit_path": str(gawat_audit_path),
    }


if __name__ == "__main__":
    summary = build_datasets()
    print("=== SavePlate ML #1 Dataset Summary ===")
    for k, v in summary.items():
        print(f"{k}: {v}")
