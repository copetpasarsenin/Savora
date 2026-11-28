"""Train, benchmark, and export SavePlate ML #1 (food safety review classifier).

Compares the existing rule-based keyword matcher against a Go-compatible
TF-IDF (unigram + bigram with clause-level negation-scope tagging) +
Logistic Regression classifier on the merged real dataset + human audit,
then exports:
  - artifacts/review_safety_model.json
  - artifacts/ml1_eval_report.json
"""

from __future__ import annotations

import html
import json
import math
import re
from collections import Counter
from pathlib import Path

import numpy as np
import pandas as pd
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import (
    accuracy_score,
    classification_report,
    confusion_matrix,
    f1_score,
)
from sklearn.model_selection import train_test_split

BASE_DIR = Path(__file__).resolve().parent
BASE_CSV = BASE_DIR / "data" / "processed" / "base_food_reviews.csv"
AUDIT_CSV = BASE_DIR / "data" / "curation" / "gawat_audit.csv"
ARTIFACTS_DIR = BASE_DIR / "artifacts"

VALID_CLASSES = {"AMAN", "WARNING", "GAWAT"}
TOKEN_PATTERN = r"[a-z0-9]{2,}"
TOKEN_RE = re.compile(TOKEN_PATTERN)
CLAUSE_SPLIT_RE = re.compile(r"[.,!?;:\n/]+")

NEGATION_WORDS = {
    "tidak", "tak", "gak", "ga", "gk", "nggak", "ngga", "nga",
    "enggak", "bukan", "belum", "blm", "tanpa", "anti", "tdk",
}
CONTRAST_WORDS = {
    "tapi", "tetapi", "namun", "tp", "cuma", "cm", "hanya",
    "sayang", "padahal", "malah",
}
NEGATION_FILLERS = {
    "ada", "yg", "yang", "pernah", "sama", "sekali", "terlalu", "rasa", "terasa",
}
NEGATION_WINDOW = 2

RULE_GAWAT_WORDS = (
    "basi", "bau busuk", "berjamur", "berlendir", "sakit perut", "keracunan",
    "busuk", "mual", "diare", "tidak layak", "berbahaya", "jamur",
    "berulat", "kadaluarsa", "kadaluwarsa", "expired",
)
RULE_WARNING_WORDS = (
    "kurang segar", "dingin", "keras", "agak asam", "bau kurang sedap",
    "kemasan rusak", "porsi kurang", "kurang hangat", "agak lembek",
    "bau", "asam", "tengik", "apek", "lembek", "berair", "hampir basi", "melempem",
)


def clean_text(text: str) -> str:
    return html.unescape(str(text or "")).strip()


def tokenize_with_negation(text: str) -> list[str]:
    """Extract lowercase tokens and tag up to NEGATION_WINDOW content words after negation."""
    cleaned = clean_text(text).lower()
    if not cleaned:
        return []

    out: list[str] = []
    for clause in CLAUSE_SPLIT_RE.split(cleaned):
        tokens = TOKEN_RE.findall(clause)
        neg_left = 0
        for tok in tokens:
            if tok in NEGATION_WORDS:
                out.append(tok)
                neg_left = NEGATION_WINDOW
            elif tok in CONTRAST_WORDS:
                out.append(tok)
                neg_left = 0
            elif neg_left > 0:
                if tok in NEGATION_FILLERS:
                    out.append(tok)
                else:
                    out.append(f"neg_{tok}")
                    neg_left -= 1
            else:
                out.append(tok)
    return out


def predict_rule_based(text: str) -> str:
    lower = clean_text(text).lower()
    for word in RULE_GAWAT_WORDS:
        if word in lower:
            return "GAWAT"
    for word in RULE_WARNING_WORDS:
        if word in lower:
            return "WARNING"
    return "AMAN"


def predict_from_exported_json(model: dict, text: str) -> tuple[str, float, dict[str, float]]:
    """Pure-Python inference mirroring the exact math exported for Go."""
    tokens = tokenize_with_negation(text)
    terms = list(tokens)
    if len(tokens) >= 2:
        terms.extend(f"{tokens[i]} {tokens[i + 1]}" for i in range(len(tokens) - 1))

    vocab: dict[str, int] = model["vocab"]
    idf: list[float] = model["idf"]
    classes: list[str] = model["classes"]
    intercept: list[float] = model["intercept"]
    coef: list[list[float]] = model["coef"]

    tf_counts: Counter[int] = Counter()
    for term in terms:
        idx = vocab.get(term)
        if idx is not None:
            tf_counts[idx] += 1

    weights: dict[int, float] = {}
    sq_sum = 0.0
    for idx, tf in tf_counts.items():
        w = (1.0 + math.log(tf)) * idf[idx]
        weights[idx] = w
        sq_sum += w * w

    if sq_sum > 0.0:
        inv_norm = 1.0 / math.sqrt(sq_sum)
        for idx in weights:
            weights[idx] *= inv_norm

    logits = []
    for c_idx in range(len(classes)):
        c_row = coef[c_idx]
        score = intercept[c_idx] + sum(c_row[idx] * w for idx, w in weights.items())
        logits.append(score)

    max_logit = max(logits)
    exps = [math.exp(x - max_logit) for x in logits]
    exp_sum = sum(exps)
    probs = {cls: exps[i] / exp_sum for i, cls in enumerate(classes)}
    best_idx = max(range(len(classes)), key=lambda i: probs[classes[i]])
    return classes[best_idx], probs[classes[best_idx]], probs


def load_merged_dataset() -> pd.DataFrame:
    base_df = pd.read_csv(BASE_CSV, dtype=str).fillna("")
    audit_df = pd.read_csv(AUDIT_CSV, encoding="utf-8-sig", dtype=str).fillna("")

    overrides = {
        row["id"]: row["human_label"].strip().upper()
        for _, row in audit_df.iterrows()
        if row["human_label"].strip()
    }

    base_df["final_label"] = base_df.apply(
        lambda row: overrides.get(row["id"], row["suggested_label"].strip().upper()),
        axis=1,
    )
    merged = base_df[base_df["final_label"].isin(VALID_CLASSES)].copy()
    merged["text"] = merged["text"].map(clean_text)
    merged = merged[merged["text"].str.len() >= 10].reset_index(drop=True)
    return merged


def evaluate_predictions(y_true: list[str], y_pred: list[str], cue_reasons: pd.Series) -> dict:
    labels = ["AMAN", "WARNING", "GAWAT"]
    report = classification_report(
        y_true, y_pred, labels=labels, output_dict=True, zero_division=0
    )
    cm = confusion_matrix(y_true, y_pred, labels=labels).tolist()

    stress_mask = cue_reasons.str.startswith("negation_conflict:") | cue_reasons.str.startswith(
        "positive_safety_context:"
    )
    stress_true = [yt for yt, m in zip(y_true, stress_mask) if m]
    stress_pred = [yp for yp, m in zip(y_pred, stress_mask) if m]
    stress_acc = accuracy_score(stress_true, stress_pred) if stress_true else 0.0

    return {
        "accuracy": round(float(accuracy_score(y_true, y_pred)), 4),
        "macro_f1": round(float(f1_score(y_true, y_pred, labels=labels, average="macro", zero_division=0)), 4),
        "weighted_f1": round(float(f1_score(y_true, y_pred, labels=labels, average="weighted", zero_division=0)), 4),
        "per_class": {
            lbl: {
                "precision": round(float(report[lbl]["precision"]), 4),
                "recall": round(float(report[lbl]["recall"]), 4),
                "f1": round(float(report[lbl]["f1-score"]), 4),
                "support": int(report[lbl]["support"]),
            }
            for lbl in labels
        },
        "confusion_matrix_labels": labels,
        "confusion_matrix": cm,
        "stress_slice_count": len(stress_true),
        "stress_slice_accuracy": round(float(stress_acc), 4),
    }


def export_model_dict(vectorizer: TfidfVectorizer, clf: LogisticRegression) -> dict:
    vocab = {term: int(idx) for term, idx in sorted(vectorizer.vocabulary_.items(), key=lambda x: x[1])}
    classes = [str(c) for c in clf.classes_]
    assert clf.coef_.shape == (len(classes), len(vocab)), f"Unexpected coef shape: {clf.coef_.shape}"
    assert clf.intercept_.shape == (len(classes),), f"Unexpected intercept shape: {clf.intercept_.shape}"

    return {
        "version": "ml1-tfidf-logreg-v2-negscope",
        "token_pattern": TOKEN_PATTERN,
        "negation_tagging": True,
        "negation_window": NEGATION_WINDOW,
        "ngram_range": [1, 2],
        "sublinear_tf": True,
        "classes": classes,
        "vocab": vocab,
        "idf": [round(float(v), 6) for v in vectorizer.idf_],
        "intercept": [round(float(v), 6) for v in clf.intercept_],
        "coef": [[round(float(v), 6) for v in row] for row in clf.coef_],
    }


def build_vectorizer() -> TfidfVectorizer:
    return TfidfVectorizer(
        tokenizer=tokenize_with_negation,
        preprocessor=None,
        lowercase=False,
        token_pattern=None,
        ngram_range=(1, 2),
        sublinear_tf=True,
        norm="l2",
        min_df=2,
        max_features=8000,
    )


def train_and_evaluate() -> dict:
    ARTIFACTS_DIR.mkdir(parents=True, exist_ok=True)
    df = load_merged_dataset()

    train_df, temp_df = train_test_split(
        df, test_size=0.30, stratify=df["final_label"], random_state=42
    )
    val_df, test_df = train_test_split(
        temp_df, test_size=0.50, stratify=temp_df["final_label"], random_state=42
    )

    vectorizer = build_vectorizer()
    X_train = vectorizer.fit_transform(train_df["text"])
    X_val = vectorizer.transform(val_df["text"])
    X_test = vectorizer.transform(test_df["text"])

    y_train = train_df["final_label"].tolist()
    y_val = val_df["final_label"].tolist()
    y_test = test_df["final_label"].tolist()

    c_scores = {}
    best_c = 1.0
    best_val_f1 = -1.0
    best_clf = None

    for c_val in (0.5, 1.0, 2.0, 4.0):
        clf = LogisticRegression(
            C=c_val,
            class_weight="balanced",
            max_iter=1000,
            random_state=42,
        )
        clf.fit(X_train, y_train)
        val_pred = clf.predict(X_val).tolist()
        val_f1 = float(f1_score(y_val, val_pred, labels=["AMAN", "WARNING", "GAWAT"], average="macro", zero_division=0))
        c_scores[str(c_val)] = round(val_f1, 4)
        if val_f1 > best_val_f1:
            best_val_f1 = val_f1
            best_c = c_val
            best_clf = clf

    assert best_clf is not None

    ml_test_pred = best_clf.predict(X_test).tolist()
    rule_test_pred = [predict_rule_based(t) for t in test_df["text"]]

    ml_eval = evaluate_predictions(y_test, ml_test_pred, test_df["cue_reason"])
    rule_eval = evaluate_predictions(y_test, rule_test_pred, test_df["cue_reason"])

    model_dict = export_model_dict(vectorizer, best_clf)
    model_path = ARTIFACTS_DIR / "review_safety_model.json"
    with open(model_path, "w", encoding="utf-8") as f:
        json.dump(model_dict, f, ensure_ascii=False, separators=(",", ":"))

    inv_vocab = {idx: term for term, idx in model_dict["vocab"].items()}
    top_features = {}
    for c_idx, cls in enumerate(model_dict["classes"]):
        top_idx = np.argsort(best_clf.coef_[c_idx])[::-1][:10]
        top_features[cls] = [
            {"term": inv_vocab[int(i)], "weight": round(float(best_clf.coef_[c_idx][i]), 4)}
            for i in top_idx
        ]

    errors = []
    for (_, row), pred in zip(test_df.iterrows(), ml_test_pred):
        if row["final_label"] != pred and ("GAWAT" in (row["final_label"], pred) or "WARNING" in (row["final_label"], pred)):
            errors.append({
                "id": row["id"],
                "true": row["final_label"],
                "pred": pred,
                "cue_reason": row["cue_reason"],
                "text": row["text"][:180],
            })
            if len(errors) >= 10:
                break

    report = {
        "dataset_total": len(df),
        "class_distribution": df["final_label"].value_counts().to_dict(),
        "splits": {"train": len(train_df), "val": len(val_df), "test": len(test_df)},
        "vocab_size": len(model_dict["vocab"]),
        "val_macro_f1_by_c": c_scores,
        "selected_c": best_c,
        "rule_based_test": rule_eval,
        "ml_test": ml_eval,
        "top_features": top_features,
        "sample_errors": errors,
        "model_path": str(model_path),
        "model_size_bytes": model_path.stat().st_size,
    }

    report_path = ARTIFACTS_DIR / "ml1_eval_report.json"
    with open(report_path, "w", encoding="utf-8") as f:
        json.dump(report, f, ensure_ascii=False, indent=2)

    return report


if __name__ == "__main__":
    rep = train_and_evaluate()
    print("=== ML #1 Training & Benchmark Complete ===")
    print(f"Dataset total: {rep['dataset_total']} | Dist: {rep['class_distribution']}")
    print(f"Splits: {rep['splits']} | Vocab: {rep['vocab_size']} | Best C: {rep['selected_c']} (val Macro-F1: {rep['val_macro_f1_by_c']})")
    print(f"Model JSON: {rep['model_size_bytes'] / 1024:.1f} KB -> {rep['model_path']}")
    print("\n--- Rule-Based Test Metrics ---")
    print(json.dumps(rep["rule_based_test"], indent=2))
    print("\n--- ML #1 (TF-IDF + LogReg + NegScope) Test Metrics ---")
    print(json.dumps(rep["ml_test"], indent=2))
    print("\n--- Top 10 Features per Class ---")
    for cls, feats in rep["top_features"].items():
        print(cls, ":", [(f["term"], f["weight"]) for f in feats])
