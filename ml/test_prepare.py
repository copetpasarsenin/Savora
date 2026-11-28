import unittest

from prepare_dataset import normalize_text, prelabel_review


class PrelabelReviewTest(unittest.TestCase):
    def test_gawat_cues_flagged(self):
        label, reason, needs_review = prelabel_review(
            "makanan basi dan berjamur bikin sakit perut", "negative"
        )
        self.assertEqual(label, "GAWAT")
        self.assertTrue(reason.startswith("gawat_cue:"))
        self.assertTrue(needs_review)

    def test_negation_before_gawat_cue_flagged_for_human_review(self):
        label, reason, needs_review = prelabel_review(
            "makanan tidak basi, masih hangat dan enak", "positive"
        )
        self.assertEqual(label, "AMAN")
        self.assertEqual(reason, "negation_conflict:basi")
        self.assertTrue(needs_review)

    def test_edible_mushroom_not_misclassified_as_gawat(self):
        label, reason, needs_review = prelabel_review(
            "sup jamur tiram enak banget dan segar", "positive"
        )
        self.assertEqual(label, "AMAN")
        self.assertEqual(reason, "default_or_positive")
        self.assertFalse(needs_review)

    def test_warning_cues_detected(self):
        label, reason, needs_review = prelabel_review(
            "nasi sudah dingin dan kemasan rusak", "negative"
        )
        self.assertEqual(label, "WARNING")
        self.assertTrue(reason.startswith("warning_cue:"))
        self.assertFalse(needs_review)

    def test_tokopedia_gawat_rotten_eggs(self):
        label, reason, needs_review = prelabel_review(
            "telor busuk semua 20 butir gak ada yg bagus 1 pun", "rating:1"
        )
        self.assertEqual(label, "GAWAT")
        self.assertEqual(reason, "gawat_cue:busuk")
        self.assertTrue(needs_review)

    def test_tokopedia_positive_expiry_is_aman(self):
        label, reason, needs_review = prelabel_review(
            "expired masih lama, pengiriman cepat, aman", "rating:5"
        )
        self.assertEqual(label, "AMAN")
        self.assertEqual(reason, "positive_safety_context:expired")
        self.assertFalse(needs_review)

    def test_tokopedia_actual_expired_is_gawat(self):
        label, reason, needs_review = prelabel_review(
            "barang sudah expired bulan lalu jangan dibeli", "rating:1"
        )
        self.assertEqual(label, "GAWAT")
        self.assertEqual(reason, "gawat_cue:expired")
        self.assertTrue(needs_review)

    def test_tokopedia_slang_negation_nga_amis_is_aman(self):
        label, reason, needs_review = prelabel_review(
            "cocok bgt, nga amis menurutku", "rating:5"
        )
        self.assertEqual(label, "AMAN")
        self.assertEqual(reason, "negation_conflict:amis")
        self.assertTrue(needs_review)

    def test_positive_bir_dingin_is_aman(self):
        label, reason, needs_review = prelabel_review(
            "bir dingin dan hawa dingin enak banget", "positive"
        )
        self.assertEqual(label, "AMAN")
        self.assertEqual(reason, "default_or_positive")
        self.assertFalse(needs_review)

    def test_warning_packaging_bocor_and_html_unescape(self):
        self.assertEqual(normalize_text("di sela&#34; tutupnya"), 'di sela" tutupnya')
        label, reason, _ = prelabel_review(
            "bungkus tepungnya bocor dan mie hancur", "rating:2"
        )
        self.assertEqual(label, "WARNING")
        self.assertEqual(reason, "warning_cue:bocor")


if __name__ == "__main__":
    unittest.main()
