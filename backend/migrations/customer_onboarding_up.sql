-- ==================================================================================
-- Onboarding minat pembeli: customer_profiles.food_interests (p_u^init AC-MFR, Pers. 11)
-- ==================================================================================
--
-- Nilai = subset nama atribut x_i (D = 11): 5 klaster (services.acmfrClusters) + 6 tag
-- (models.AllowedProductTags). Adapter mengubahnya menjadi vektor biner p_u^init.
-- NULL = pembeli belum menjawab onboarding; '[]' = dilewati (tanpa p_u^init, USER_COLD_START_BASE).
-- jsonb + serializer json di GORM, sama dengan products.tags / products.allergens.
-- Idempoten. Pasangan rollback: customer_onboarding_down.sql.
-- Urutan ke Supabase: ... -> allergens -> price_check -> customer_onboarding, SEBELUM deploy backend.
-- ==================================================================================

BEGIN;

ALTER TABLE customer_profiles ADD COLUMN IF NOT EXISTS food_interests jsonb;

ALTER TABLE customer_profiles DROP CONSTRAINT IF EXISTS customer_profiles_food_interests_check;
ALTER TABLE customer_profiles ADD CONSTRAINT customer_profiles_food_interests_check CHECK (
  food_interests IS NULL OR (
    jsonb_typeof(food_interests) = 'array'
    AND food_interests <@ '["Main Course / Staples","Healthy Food & Salad","Beverage","Bakery & Pastry","Dessert & Snack","Halal","Vegetarian","Gluten Free","Pedas","Vegan","Organik"]'::jsonb
  )
);

COMMIT;
