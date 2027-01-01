-- Snapshot struktur DB (tanpa data) untuk scripts/check.sh. Bukan migrasi: jangan dijalankan ke DB lain.
-- Dipakai karena AutoMigrate tidak menghasilkan skema yang sama (mis. audit_logs tidak ada).
-- Buat ulang setiap kali ada migrasi baru, setelah migrasi itu masuk ke savora-local-db:
--   (sed '/^$/q' scripts/check-schema.sql; docker exec savora-local-db pg_dump -U postgres -d savora --schema-only -n public --no-owner --no-acl | grep -vE '^\\(un)?restrict ') > /tmp/s.sql && mv /tmp/s.sql scripts/check-schema.sql

--
-- PostgreSQL database dump
--


-- Dumped from database version 17.12 (Debian 17.12-1.pgdg13+1)
-- Dumped by pg_dump version 17.12 (Debian 17.12-1.pgdg13+1)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: public; Type: SCHEMA; Schema: -; Owner: -
--

CREATE SCHEMA public;


--
-- Name: SCHEMA public; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON SCHEMA public IS 'standard public schema';


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: ad_metrics; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ad_metrics (
    id bigint NOT NULL,
    ad_id bigint NOT NULL,
    impressions bigint DEFAULT 0,
    clicks bigint DEFAULT 0,
    ctr numeric(5,2) DEFAULT 0,
    date date NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


--
-- Name: ad_metrics_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.ad_metrics_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: ad_metrics_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.ad_metrics_id_seq OWNED BY public.ad_metrics.id;


--
-- Name: advertisements; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.advertisements (
    id bigint NOT NULL,
    umkm_id bigint,
    product_id bigint,
    package_id text,
    headline text,
    cta text,
    status character varying(50) DEFAULT 'PENDING'::character varying,
    price numeric,
    duration_days bigint,
    start_at timestamp with time zone,
    end_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    advertiser_id bigint NOT NULL,
    advertiser_type character varying(50) NOT NULL,
    title character varying(255) NOT NULL,
    image_url character varying(500),
    target_url character varying(500),
    service_fee numeric(10,2) NOT NULL,
    approved_by bigint,
    approved_at timestamp with time zone,
    starts_at timestamp with time zone,
    expires_at timestamp with time zone
);


--
-- Name: advertisements_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.advertisements_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: advertisements_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.advertisements_id_seq OWNED BY public.advertisements.id;


--
-- Name: app_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.app_settings (
    id bigint NOT NULL,
    key text,
    value text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


--
-- Name: app_settings_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.app_settings_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: app_settings_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.app_settings_id_seq OWNED BY public.app_settings.id;


--
-- Name: audit_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_logs (
    id bigint NOT NULL,
    actor_id bigint,
    action character varying(100) NOT NULL,
    target_type character varying(50) NOT NULL,
    target_id bigint,
    note text,
    created_at timestamp with time zone,
    result character varying(20),
    ip character varying(45),
    CONSTRAINT audit_logs_result_check CHECK (((result)::text = ANY ((ARRAY['SUCCESS'::character varying, 'FAILED'::character varying, 'DENIED'::character varying])::text[])))
);


--
-- Name: audit_logs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.audit_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: audit_logs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.audit_logs_id_seq OWNED BY public.audit_logs.id;


--
-- Name: customer_profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.customer_profiles (
    id bigint NOT NULL,
    user_id bigint,
    phone character varying(20),
    address text,
    avatar character varying(255),
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    city character varying(100) DEFAULT ''::character varying NOT NULL,
    food_interests jsonb,
    CONSTRAINT customer_profiles_food_interests_check CHECK (((food_interests IS NULL) OR ((jsonb_typeof(food_interests) = 'array'::text) AND (food_interests <@ '["Main Course / Staples", "Healthy Food & Salad", "Beverage", "Bakery & Pastry", "Dessert & Snack", "Halal", "Vegetarian", "Gluten Free", "Pedas", "Vegan", "Organik"]'::jsonb))))
);


--
-- Name: customer_profiles_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.customer_profiles_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: customer_profiles_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.customer_profiles_id_seq OWNED BY public.customer_profiles.id;


--
-- Name: donation_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.donation_history (
    id integer NOT NULL,
    offer_id integer NOT NULL,
    mitra_id integer NOT NULL,
    donor_id integer NOT NULL,
    portions_saved integer NOT NULL,
    weight_kg double precision,
    proof_photo_url character varying(500),
    pickup_notes text,
    pickup_date timestamp without time zone NOT NULL,
    created_at timestamp without time zone DEFAULT now(),
    updated_at timestamp without time zone DEFAULT now()
);


--
-- Name: donation_history_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.donation_history_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: donation_history_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.donation_history_id_seq OWNED BY public.donation_history.id;


--
-- Name: donation_offers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.donation_offers (
    id integer NOT NULL,
    donor_id integer NOT NULL,
    donor_type character varying(50) NOT NULL,
    mitra_id integer,
    category character varying(100) NOT NULL,
    food_name character varying(255) NOT NULL,
    food_type character varying(100),
    quantity integer NOT NULL,
    weight double precision,
    description text,
    pickup_address text NOT NULL,
    contact_phone character varying(20) NOT NULL,
    available_from timestamp without time zone NOT NULL,
    available_until timestamp without time zone NOT NULL,
    status character varying(50) DEFAULT 'PENDING'::character varying,
    rejection_reason text,
    photo_url character varying(500),
    notes text,
    accepted_at timestamp without time zone,
    completed_at timestamp without time zone,
    created_at timestamp without time zone DEFAULT now(),
    updated_at timestamp without time zone DEFAULT now(),
    title character varying(255) DEFAULT ''::character varying NOT NULL
);


--
-- Name: donation_offers_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.donation_offers_id_seq
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: donation_offers_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.donation_offers_id_seq OWNED BY public.donation_offers.id;


--
-- Name: help_tickets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.help_tickets (
    id bigint NOT NULL,
    order_id bigint,
    reporter_id bigint,
    category character varying(100) NOT NULL,
    description text,
    proof_url character varying(500),
    status character varying(50) DEFAULT 'OPEN'::character varying,
    admin_note text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


--
-- Name: help_tickets_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.help_tickets_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: help_tickets_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.help_tickets_id_seq OWNED BY public.help_tickets.id;


--
-- Name: keyword_scores; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.keyword_scores (
    id bigint NOT NULL,
    umkm_id bigint,
    total_aman bigint,
    total_warning bigint,
    total_gawat bigint,
    safety_level text,
    updated_at timestamp with time zone
);


--
-- Name: keyword_scores_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.keyword_scores_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: keyword_scores_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.keyword_scores_id_seq OWNED BY public.keyword_scores.id;


--
-- Name: mitra_donasi_profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mitra_donasi_profiles (
    id bigint NOT NULL,
    user_id bigint,
    org_name character varying(255) NOT NULL,
    phone character varying(20),
    address text,
    description text,
    document_url character varying(500),
    verification_status character varying(50) DEFAULT 'PENDING'::character varying,
    verified_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    nomor_akta_pendirian character varying(100),
    akta_pendirian_url character varying(500),
    nomor_sk_kemenkumham character varying(100),
    sk_kemenkumham_url character varying(500),
    npwp_yayasan character varying(50),
    npwp_yayasan_url character varying(500),
    ktp_penanggung_jawab_url character varying(500),
    selfie_ktp_url character varying(500),
    foto_fasilitas_url character varying(500),
    nib_url character varying(500),
    tanda_daftar_lks_url character varying(500),
    category character varying(50),
    admin_note text
);


--
-- Name: mitra_donasi_profiles_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.mitra_donasi_profiles_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: mitra_donasi_profiles_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.mitra_donasi_profiles_id_seq OWNED BY public.mitra_donasi_profiles.id;


--
-- Name: mitra_pengolah_applications; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mitra_pengolah_applications (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    nama_organisasi character varying(255) NOT NULL,
    kategori character varying(100) NOT NULL,
    alamat_lokasi text NOT NULL,
    kapasitas_pengolahan character varying(255) NOT NULL,
    nama_penanggung_jawab character varying(255) NOT NULL,
    kontak_telepon character varying(20) NOT NULL,
    kontak_email character varying(255) NOT NULL,
    jadwal_pickup character varying(255) NOT NULL,
    dokumen_legalitas_url character varying(500),
    foto_fasilitas_url character varying(500),
    deskripsi_singkat text NOT NULL,
    verification_status character varying(50) DEFAULT 'PENDING'::character varying,
    rejection_reason text,
    verified_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


--
-- Name: mitra_pengolah_applications_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.mitra_pengolah_applications_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: mitra_pengolah_applications_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.mitra_pengolah_applications_id_seq OWNED BY public.mitra_pengolah_applications.id;


--
-- Name: notifications; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notifications (
    id bigint NOT NULL,
    umkm_id bigint NOT NULL,
    title text NOT NULL,
    message text NOT NULL,
    is_read boolean DEFAULT false,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint NOT NULL,
    user_role character varying(20) NOT NULL
);


--
-- Name: notifications_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.notifications_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: notifications_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.notifications_id_seq OWNED BY public.notifications.id;


--
-- Name: order_items; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.order_items (
    id bigint NOT NULL,
    order_id bigint,
    product_id bigint,
    quantity bigint,
    price numeric
);


--
-- Name: order_items_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.order_items_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: order_items_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.order_items_id_seq OWNED BY public.order_items.id;


--
-- Name: orders; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.orders (
    id bigint NOT NULL,
    umkm_id bigint,
    customer_name text,
    total_amount numeric,
    status text,
    pickup_time text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    customer_id bigint,
    product_id bigint,
    quantity bigint,
    subtotal numeric,
    service_fee numeric,
    total_price numeric,
    payment_method text,
    payment_status text,
    pickup_code character varying(10),
    reserved_until timestamp with time zone,
    pickup_deadline timestamp with time zone,
    cancel_reason text,
    paid_at timestamp with time zone,
    completed_at timestamp with time zone,
    weight_per_portion_snapshot numeric,
    unit_price numeric,
    price_tier text,
    s_urg double precision
);


--
-- Name: orders_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.orders_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: orders_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.orders_id_seq OWNED BY public.orders.id;


--
-- Name: payment_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.payment_logs (
    id bigint NOT NULL,
    payment_id bigint,
    event text,
    raw_payload text,
    token_valid boolean,
    created_at timestamp with time zone
);


--
-- Name: payment_logs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.payment_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: payment_logs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.payment_logs_id_seq OWNED BY public.payment_logs.id;


--
-- Name: payments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.payments (
    id bigint NOT NULL,
    order_id bigint,
    provider text,
    provider_order_id text,
    amount numeric,
    service_fee_amount numeric,
    payment_status text,
    payment_url text,
    signature_verified boolean,
    paid_at timestamp with time zone,
    expired_at timestamp with time zone,
    created_at timestamp with time zone
);


--
-- Name: payments_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.payments_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: payments_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.payments_id_seq OWNED BY public.payments.id;


--
-- Name: platform_revenue; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_revenue (
    id bigint NOT NULL,
    source_type character varying(50) NOT NULL,
    source_id bigint NOT NULL,
    amount numeric(10,2) NOT NULL,
    service_fee_amount numeric(10,2) NOT NULL,
    description text,
    created_at timestamp with time zone
);


--
-- Name: platform_revenue_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.platform_revenue_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: platform_revenue_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.platform_revenue_id_seq OWNED BY public.platform_revenue.id;


--
-- Name: platform_revenues; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.platform_revenues (
    id bigint NOT NULL,
    source_type text,
    source_id bigint,
    amount numeric,
    service_fee_amount numeric,
    description text,
    created_at timestamp with time zone
);


--
-- Name: platform_revenues_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.platform_revenues_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: platform_revenues_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.platform_revenues_id_seq OWNED BY public.platform_revenues.id;


--
-- Name: products; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.products (
    id bigint NOT NULL,
    umkm_id bigint,
    name text,
    category text,
    description text,
    photo_url text,
    original_price numeric,
    rescue_price numeric,
    stock bigint,
    weight_per_portion numeric,
    pickup_address text,
    food_trust_status text,
    expires_at timestamp with time zone,
    status text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    production_time timestamp with time zone,
    packaging_condition text,
    storage_method text,
    min_price numeric,
    food_score bigint,
    initial_stock bigint DEFAULT 0 NOT NULL,
    pickup_deadline timestamp with time zone,
    tags jsonb DEFAULT '[]'::jsonb NOT NULL,
    dynamic_pricing_enabled boolean DEFAULT true NOT NULL,
    allergens jsonb DEFAULT '[]'::jsonb NOT NULL,
    CONSTRAINT products_allergens_check CHECK (((jsonb_typeof(allergens) = 'array'::text) AND (allergens <@ '["Telur", "Susu", "Seafood", "Kacang", "Kedelai", "Lainnya"]'::jsonb))),
    CONSTRAINT products_min_price_check CHECK (((COALESCE(min_price, (0)::numeric) = (0)::numeric) OR ((min_price > (0)::numeric) AND (min_price <= COALESCE(rescue_price, (0)::numeric)))))
);


--
-- Name: products_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.products_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: products_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.products_id_seq OWNED BY public.products.id;


--
-- Name: review_keywords; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.review_keywords (
    id bigint NOT NULL,
    review_id bigint,
    keyword text,
    level text,
    created_at timestamp with time zone
);


--
-- Name: review_keywords_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.review_keywords_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: review_keywords_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.review_keywords_id_seq OWNED BY public.review_keywords.id;


--
-- Name: reviews; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.reviews (
    id bigint NOT NULL,
    umkm_id bigint,
    customer_name text,
    rating bigint,
    comment text,
    sentiment text,
    created_at timestamp with time zone,
    order_id bigint,
    reviewer_id bigint,
    target_id bigint,
    keywords text
);


--
-- Name: reviews_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.reviews_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: reviews_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.reviews_id_seq OWNED BY public.reviews.id;


--
-- Name: umkm_profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.umkm_profiles (
    id bigint NOT NULL,
    user_id bigint,
    nama_bisnis character varying(255) NOT NULL,
    jenis_bisnis character varying(100) NOT NULL,
    alamat_operasional text NOT NULL,
    kontak_telepon character varying(20) NOT NULL,
    estimasi_volume_sampah character varying(255) NOT NULL,
    jam_operasional character varying(255) NOT NULL,
    dokumen_url character varying(500),
    verification_status character varying(50) DEFAULT 'PENDING'::character varying,
    rejection_reason text,
    verified_at timestamp with time zone,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    business_name text,
    address text,
    geo_location text,
    rating numeric,
    city character varying(100) DEFAULT ''::character varying NOT NULL,
    latitude double precision,
    longitude double precision,
    CONSTRAINT chk_umkm_profiles_latitude CHECK (((latitude >= ('-90'::integer)::double precision) AND (latitude <= (90)::double precision))),
    CONSTRAINT chk_umkm_profiles_latlon_pair CHECK (((latitude IS NULL) = (longitude IS NULL))),
    CONSTRAINT chk_umkm_profiles_longitude CHECK (((longitude >= ('-180'::integer)::double precision) AND (longitude <= (180)::double precision)))
);


--
-- Name: umkm_profiles_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.umkm_profiles_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: umkm_profiles_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.umkm_profiles_id_seq OWNED BY public.umkm_profiles.id;


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id bigint NOT NULL,
    name character varying(255) NOT NULL,
    email character varying(255) NOT NULL,
    role character varying(50) NOT NULL,
    status character varying(50) DEFAULT 'ACTIVE'::character varying,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    password character varying(255) NOT NULL,
    token_version integer DEFAULT 1 NOT NULL
);


--
-- Name: users_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.users_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: users_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.users_id_seq OWNED BY public.users.id;


--
-- Name: waste_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.waste_logs (
    id bigint NOT NULL,
    umkm_id bigint NOT NULL,
    food_name text NOT NULL,
    category text NOT NULL,
    estimated_weight numeric NOT NULL,
    reason text,
    photo_url text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


--
-- Name: waste_logs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.waste_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: waste_logs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.waste_logs_id_seq OWNED BY public.waste_logs.id;


--
-- Name: ad_metrics id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_metrics ALTER COLUMN id SET DEFAULT nextval('public.ad_metrics_id_seq'::regclass);


--
-- Name: advertisements id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.advertisements ALTER COLUMN id SET DEFAULT nextval('public.advertisements_id_seq'::regclass);


--
-- Name: app_settings id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.app_settings ALTER COLUMN id SET DEFAULT nextval('public.app_settings_id_seq'::regclass);


--
-- Name: audit_logs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs ALTER COLUMN id SET DEFAULT nextval('public.audit_logs_id_seq'::regclass);


--
-- Name: customer_profiles id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_profiles ALTER COLUMN id SET DEFAULT nextval('public.customer_profiles_id_seq'::regclass);


--
-- Name: donation_history id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_history ALTER COLUMN id SET DEFAULT nextval('public.donation_history_id_seq'::regclass);


--
-- Name: donation_offers id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_offers ALTER COLUMN id SET DEFAULT nextval('public.donation_offers_id_seq'::regclass);


--
-- Name: help_tickets id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.help_tickets ALTER COLUMN id SET DEFAULT nextval('public.help_tickets_id_seq'::regclass);


--
-- Name: keyword_scores id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.keyword_scores ALTER COLUMN id SET DEFAULT nextval('public.keyword_scores_id_seq'::regclass);


--
-- Name: mitra_donasi_profiles id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mitra_donasi_profiles ALTER COLUMN id SET DEFAULT nextval('public.mitra_donasi_profiles_id_seq'::regclass);


--
-- Name: mitra_pengolah_applications id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mitra_pengolah_applications ALTER COLUMN id SET DEFAULT nextval('public.mitra_pengolah_applications_id_seq'::regclass);


--
-- Name: notifications id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications ALTER COLUMN id SET DEFAULT nextval('public.notifications_id_seq'::regclass);


--
-- Name: order_items id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.order_items ALTER COLUMN id SET DEFAULT nextval('public.order_items_id_seq'::regclass);


--
-- Name: orders id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.orders ALTER COLUMN id SET DEFAULT nextval('public.orders_id_seq'::regclass);


--
-- Name: payment_logs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.payment_logs ALTER COLUMN id SET DEFAULT nextval('public.payment_logs_id_seq'::regclass);


--
-- Name: payments id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.payments ALTER COLUMN id SET DEFAULT nextval('public.payments_id_seq'::regclass);


--
-- Name: platform_revenue id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_revenue ALTER COLUMN id SET DEFAULT nextval('public.platform_revenue_id_seq'::regclass);


--
-- Name: platform_revenues id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_revenues ALTER COLUMN id SET DEFAULT nextval('public.platform_revenues_id_seq'::regclass);


--
-- Name: products id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.products ALTER COLUMN id SET DEFAULT nextval('public.products_id_seq'::regclass);


--
-- Name: review_keywords id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review_keywords ALTER COLUMN id SET DEFAULT nextval('public.review_keywords_id_seq'::regclass);


--
-- Name: reviews id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.reviews ALTER COLUMN id SET DEFAULT nextval('public.reviews_id_seq'::regclass);


--
-- Name: umkm_profiles id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.umkm_profiles ALTER COLUMN id SET DEFAULT nextval('public.umkm_profiles_id_seq'::regclass);


--
-- Name: users id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users ALTER COLUMN id SET DEFAULT nextval('public.users_id_seq'::regclass);


--
-- Name: waste_logs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.waste_logs ALTER COLUMN id SET DEFAULT nextval('public.waste_logs_id_seq'::regclass);


--
-- Name: ad_metrics ad_metrics_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_metrics
    ADD CONSTRAINT ad_metrics_pkey PRIMARY KEY (id);


--
-- Name: advertisements advertisements_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.advertisements
    ADD CONSTRAINT advertisements_pkey PRIMARY KEY (id);


--
-- Name: app_settings app_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.app_settings
    ADD CONSTRAINT app_settings_pkey PRIMARY KEY (id);


--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);


--
-- Name: customer_profiles customer_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_profiles
    ADD CONSTRAINT customer_profiles_pkey PRIMARY KEY (id);


--
-- Name: donation_history donation_history_offer_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_history
    ADD CONSTRAINT donation_history_offer_id_key UNIQUE (offer_id);


--
-- Name: donation_history donation_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_history
    ADD CONSTRAINT donation_history_pkey PRIMARY KEY (id);


--
-- Name: donation_offers donation_offers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_offers
    ADD CONSTRAINT donation_offers_pkey PRIMARY KEY (id);


--
-- Name: help_tickets help_tickets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.help_tickets
    ADD CONSTRAINT help_tickets_pkey PRIMARY KEY (id);


--
-- Name: keyword_scores keyword_scores_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.keyword_scores
    ADD CONSTRAINT keyword_scores_pkey PRIMARY KEY (id);


--
-- Name: mitra_donasi_profiles mitra_donasi_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mitra_donasi_profiles
    ADD CONSTRAINT mitra_donasi_profiles_pkey PRIMARY KEY (id);


--
-- Name: mitra_pengolah_applications mitra_pengolah_applications_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mitra_pengolah_applications
    ADD CONSTRAINT mitra_pengolah_applications_pkey PRIMARY KEY (id);


--
-- Name: notifications notifications_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);


--
-- Name: order_items order_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.order_items
    ADD CONSTRAINT order_items_pkey PRIMARY KEY (id);


--
-- Name: orders orders_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.orders
    ADD CONSTRAINT orders_pkey PRIMARY KEY (id);


--
-- Name: payment_logs payment_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.payment_logs
    ADD CONSTRAINT payment_logs_pkey PRIMARY KEY (id);


--
-- Name: payments payments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.payments
    ADD CONSTRAINT payments_pkey PRIMARY KEY (id);


--
-- Name: platform_revenue platform_revenue_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_revenue
    ADD CONSTRAINT platform_revenue_pkey PRIMARY KEY (id);


--
-- Name: platform_revenues platform_revenues_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.platform_revenues
    ADD CONSTRAINT platform_revenues_pkey PRIMARY KEY (id);


--
-- Name: products products_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_pkey PRIMARY KEY (id);


--
-- Name: review_keywords review_keywords_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review_keywords
    ADD CONSTRAINT review_keywords_pkey PRIMARY KEY (id);


--
-- Name: reviews reviews_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.reviews
    ADD CONSTRAINT reviews_pkey PRIMARY KEY (id);


--
-- Name: umkm_profiles umkm_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.umkm_profiles
    ADD CONSTRAINT umkm_profiles_pkey PRIMARY KEY (id);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: waste_logs waste_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.waste_logs
    ADD CONSTRAINT waste_logs_pkey PRIMARY KEY (id);


--
-- Name: idx_ad_metrics_ad_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ad_metrics_ad_id ON public.ad_metrics USING btree (ad_id);


--
-- Name: idx_ad_metrics_date; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ad_metrics_date ON public.ad_metrics USING btree (date);


--
-- Name: idx_app_settings_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_app_settings_key ON public.app_settings USING btree (key);


--
-- Name: idx_audit_logs_actor_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_actor_id ON public.audit_logs USING btree (actor_id);


--
-- Name: idx_audit_logs_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_created_at ON public.audit_logs USING btree (created_at);


--
-- Name: idx_audit_logs_target_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_target_id ON public.audit_logs USING btree (target_id);


--
-- Name: idx_customer_profiles_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_customer_profiles_user_id ON public.customer_profiles USING btree (user_id);


--
-- Name: idx_donation_history_mitra_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_donation_history_mitra_id ON public.donation_history USING btree (mitra_id);


--
-- Name: idx_donation_offers_category; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_donation_offers_category ON public.donation_offers USING btree (category);


--
-- Name: idx_donation_offers_mitra_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_donation_offers_mitra_id ON public.donation_offers USING btree (mitra_id);


--
-- Name: idx_donation_offers_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_donation_offers_status ON public.donation_offers USING btree (status);


--
-- Name: idx_help_tickets_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_help_tickets_created_at ON public.help_tickets USING btree (created_at);


--
-- Name: idx_help_tickets_order_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_help_tickets_order_id ON public.help_tickets USING btree (order_id);


--
-- Name: idx_help_tickets_reporter_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_help_tickets_reporter_id ON public.help_tickets USING btree (reporter_id);


--
-- Name: idx_keyword_scores_umkm_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_keyword_scores_umkm_id ON public.keyword_scores USING btree (umkm_id);


--
-- Name: idx_mitra_donasi_profiles_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_mitra_donasi_profiles_user_id ON public.mitra_donasi_profiles USING btree (user_id);


--
-- Name: idx_mitra_pengolah_applications_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_mitra_pengolah_applications_user_id ON public.mitra_pengolah_applications USING btree (user_id);


--
-- Name: idx_notifications_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notifications_user_id ON public.notifications USING btree (user_id);


--
-- Name: idx_orders_customer_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_orders_customer_status ON public.orders USING btree (customer_id, status);


--
-- Name: idx_orders_pickup_code; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_orders_pickup_code ON public.orders USING btree (pickup_code);


--
-- Name: idx_orders_product_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_orders_product_status ON public.orders USING btree (product_id, status);


--
-- Name: idx_payments_order_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_payments_order_id ON public.payments USING btree (order_id);


--
-- Name: idx_platform_revenue_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_platform_revenue_created_at ON public.platform_revenue USING btree (created_at);


--
-- Name: idx_platform_revenue_source_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_platform_revenue_source_id ON public.platform_revenue USING btree (source_id);


--
-- Name: idx_platform_revenue_source_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_platform_revenue_source_type ON public.platform_revenue USING btree (source_type);


--
-- Name: idx_review_keywords_review_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_review_keywords_review_id ON public.review_keywords USING btree (review_id);


--
-- Name: idx_reviews_order_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_reviews_order_id ON public.reviews USING btree (order_id);


--
-- Name: idx_umkm_profiles_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_umkm_profiles_user_id ON public.umkm_profiles USING btree (user_id);


--
-- Name: idx_users_email; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_email ON public.users USING btree (email);


--
-- Name: donation_history donation_history_donor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_history
    ADD CONSTRAINT donation_history_donor_id_fkey FOREIGN KEY (donor_id) REFERENCES public.users(id);


--
-- Name: donation_history donation_history_mitra_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_history
    ADD CONSTRAINT donation_history_mitra_id_fkey FOREIGN KEY (mitra_id) REFERENCES public.mitra_donasi_profiles(id);


--
-- Name: donation_history donation_history_offer_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_history
    ADD CONSTRAINT donation_history_offer_id_fkey FOREIGN KEY (offer_id) REFERENCES public.donation_offers(id);


--
-- Name: donation_offers donation_offers_donor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_offers
    ADD CONSTRAINT donation_offers_donor_id_fkey FOREIGN KEY (donor_id) REFERENCES public.users(id);


--
-- Name: donation_offers donation_offers_mitra_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.donation_offers
    ADD CONSTRAINT donation_offers_mitra_id_fkey FOREIGN KEY (mitra_id) REFERENCES public.mitra_donasi_profiles(id);


--
-- Name: ad_metrics fk_ad_metrics_advertisement; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ad_metrics
    ADD CONSTRAINT fk_ad_metrics_advertisement FOREIGN KEY (ad_id) REFERENCES public.advertisements(id);


--
-- Name: advertisements fk_advertisements_advertiser; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.advertisements
    ADD CONSTRAINT fk_advertisements_advertiser FOREIGN KEY (advertiser_id) REFERENCES public.users(id);


--
-- Name: advertisements fk_advertisements_approver; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.advertisements
    ADD CONSTRAINT fk_advertisements_approver FOREIGN KEY (approved_by) REFERENCES public.users(id);


--
-- Name: audit_logs fk_audit_logs_actor; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT fk_audit_logs_actor FOREIGN KEY (actor_id) REFERENCES public.users(id);


--
-- Name: customer_profiles fk_customer_profiles_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_profiles
    ADD CONSTRAINT fk_customer_profiles_user FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: help_tickets fk_help_tickets_order; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.help_tickets
    ADD CONSTRAINT fk_help_tickets_order FOREIGN KEY (order_id) REFERENCES public.orders(id);


--
-- Name: help_tickets fk_help_tickets_reporter; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.help_tickets
    ADD CONSTRAINT fk_help_tickets_reporter FOREIGN KEY (reporter_id) REFERENCES public.users(id);


--
-- Name: keyword_scores fk_keyword_scores_umkm; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.keyword_scores
    ADD CONSTRAINT fk_keyword_scores_umkm FOREIGN KEY (umkm_id) REFERENCES public.umkm_profiles(id);


--
-- Name: mitra_donasi_profiles fk_mitra_donasi_profiles_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mitra_donasi_profiles
    ADD CONSTRAINT fk_mitra_donasi_profiles_user FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: mitra_pengolah_applications fk_mitra_pengolah_applications_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mitra_pengolah_applications
    ADD CONSTRAINT fk_mitra_pengolah_applications_user FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: order_items fk_order_items_product; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.order_items
    ADD CONSTRAINT fk_order_items_product FOREIGN KEY (product_id) REFERENCES public.products(id);


--
-- Name: orders fk_orders_customer; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.orders
    ADD CONSTRAINT fk_orders_customer FOREIGN KEY (customer_id) REFERENCES public.users(id);


--
-- Name: order_items fk_orders_order_items; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.order_items
    ADD CONSTRAINT fk_orders_order_items FOREIGN KEY (order_id) REFERENCES public.orders(id);


--
-- Name: payments fk_orders_payment; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.payments
    ADD CONSTRAINT fk_orders_payment FOREIGN KEY (order_id) REFERENCES public.orders(id);


--
-- Name: orders fk_orders_product; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.orders
    ADD CONSTRAINT fk_orders_product FOREIGN KEY (product_id) REFERENCES public.products(id);


--
-- Name: payment_logs fk_payment_logs_payment; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.payment_logs
    ADD CONSTRAINT fk_payment_logs_payment FOREIGN KEY (payment_id) REFERENCES public.payments(id);


--
-- Name: payments fk_payments_order; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.payments
    ADD CONSTRAINT fk_payments_order FOREIGN KEY (order_id) REFERENCES public.orders(id);


--
-- Name: review_keywords fk_reviews_review_keywords; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review_keywords
    ADD CONSTRAINT fk_reviews_review_keywords FOREIGN KEY (review_id) REFERENCES public.reviews(id);


--
-- Name: umkm_profiles fk_umkm_profiles_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.umkm_profiles
    ADD CONSTRAINT fk_umkm_profiles_user FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: customer_profiles fk_users_customer_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.customer_profiles
    ADD CONSTRAINT fk_users_customer_profile FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: mitra_donasi_profiles fk_users_mitra_donasi_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mitra_donasi_profiles
    ADD CONSTRAINT fk_users_mitra_donasi_profile FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: umkm_profiles fk_users_umkm_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.umkm_profiles
    ADD CONSTRAINT fk_users_umkm_profile FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- PostgreSQL database dump complete
--


