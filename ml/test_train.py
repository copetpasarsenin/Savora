import json
import math
import unittest
from pathlib import Path

from sklearn.linear_model import LogisticRegression
from sklearn.model_selection import train_test_split

from train_review_classifier import (
    ARTIFACTS_DIR,
    build_vectorizer,
    load_merged_dataset,
    predict_from_exported_json,
    tokenize_with_negation,
)


class ExportedModelParityTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        model_path = Path(ARTIFACTS_DIR) / "review_safety_model.json"
        if not model_path.exists():
            raise RuntimeError("Run train_review_classifier.py before test_train.py")
        with open(model_path, encoding="utf-8") as f:
            cls.exported = json.load(f)

    def test_exported_schema_and_classes(self):
        self.assertTrue(self.exported.get("negation_tagging"))
        self.assertEqual(self.exported.get("negation_window"), 2)
        self.assertEqual(set(self.exported["classes"]), {"AMAN", "WARNING", "GAWAT"})
        self.assertEqual(len(self.exported["idf"]), len(self.exported["vocab"]))
        self.assertEqual(len(self.exported["coef"]), 3)
        self.assertEqual(len(self.exported["intercept"]), 3)

    def test_negation_scope_tokenizer(self):
        self.assertEqual(
            tokenize_with_negation("makanan tidak basi, enak"),
            ["makanan", "tidak", "neg_basi", "enak"],
        )
        self.assertEqual(
            tokenize_with_negation("tidak enak tapi basi"),
            ["tidak", "neg_enak", "tapi", "basi"],
        )
        self.assertEqual(
            tokenize_with_negation("tdk ada yg busuk"),
            ["tdk", "ada", "yg", "neg_busuk"],
        )

    def test_empty_and_punctuation_text_safe(self):
        for text in ("", "   ", "!!! ??? ..."):
            label, conf, probs = predict_from_exported_json(self.exported, text)
            self.assertIn(label, {"AMAN", "WARNING", "GAWAT"})
            self.assertFalse(math.isnan(conf))
            self.assertAlmostEqual(sum(probs.values()), 1.0, places=6)

    def test_negation_and_gawat_predictions(self):
        lbl_safe, _, _ = predict_from_exported_json(
            self.exported, "makanan tidak basi, expired masih lama dan hangat"
        )
        self.assertEqual(lbl_safe, "AMAN")

        lbl_gawat, _, _ = predict_from_exported_json(
            self.exported, "telor busuk semua bau tidak enak dan berlendir"
        )
        self.assertEqual(lbl_gawat, "GAWAT")

        lbl_contrast, _, _ = predict_from_exported_json(
            self.exported, "tidak enak tapi basi"
        )
        self.assertEqual(lbl_contrast, "GAWAT")

    def test_json_inference_matches_sklearn_within_tolerance(self):
        df = load_merged_dataset()
        train_df, _ = train_test_split(
            df, test_size=0.30, stratify=df["final_label"], random_state=42
        )
        report_path = Path(ARTIFACTS_DIR) / "ml1_eval_report.json"
        with open(report_path, encoding="utf-8") as f:
            c_val = float(json.load(f)["selected_c"])

        vec = build_vectorizer()
        X_train = vec.fit_transform(train_df["text"])
        clf = LogisticRegression(
            C=c_val, class_weight="balanced", max_iter=1000, random_state=42
        )
        clf.fit(X_train, train_df["final_label"].tolist())

        samples = [
            "makanan tidak basi, expired masih lama dan hangat",
            "telor busuk semua bau tidak enak dan berlendir",
            "kemasan bocor dan nasi sudah dingin sekali",
            "produk mantap segar enak banget recommended",
            "tidak enak tapi basi",
        ]
        sk_probs = clf.predict_proba(vec.transform(samples))
        sk_classes = list(clf.classes_)

        for text, sk_row in zip(samples, sk_probs):
            _, _, json_probs = predict_from_exported_json(self.exported, text)
            for cls_name, sk_p in zip(sk_classes, sk_row):
                self.assertAlmostEqual(json_probs[cls_name], float(sk_p), places=4)


if __name__ == "__main__":
    unittest.main()
