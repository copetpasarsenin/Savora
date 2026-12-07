"""KSI SQLi test runner (format LKM: TC-01..TC-04 + TC-05 tambahan).
Localhost + database dummy saja, payload non-destruktif saja.
Usage: python3 -I sqli_test.py <out.json>"""
import json, re, sys, time, urllib.request, urllib.parse, urllib.error

def mask(t):
    return re.sub(r"eyJ[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]*)*", "***", t)  # samarkan JWT


BASE = "http://127.0.0.1:3901/api"
assert BASE.startswith("http://127.0.0.1"), "localhost only"

SQ = "'"                      # TC-03 special character
BOOL = "' OR '1'='1' --"      # TC-04 payload persis dari modul


def req(method, path, body=None, token=None):
    if method == "GETRAW":  # path dikirim apa adanya (tanda kutip mentah, tanpa URL-encode)
        import http.client
        c = http.client.HTTPConnection("127.0.0.1", 3901, timeout=15)
        t0 = time.time()
        c.request("GET", "/api" + path)
        r = c.getresponse()
        return r.status, r.read().decode(), round(time.time() - t0, 2)
    data = json.dumps(body).encode() if body is not None else None
    r = urllib.request.Request(BASE + path, data=data, method=method)
    r.add_header("Content-Type", "application/json")
    if token:
        r.add_header("Authorization", "Bearer " + token)
    t0 = time.time()
    try:
        with urllib.request.urlopen(r, timeout=15) as resp:
            code, raw = resp.status, resp.read().decode()
    except urllib.error.HTTPError as e:
        code, raw = e.code, e.read().decode()
    return code, raw, round(time.time() - t0, 2)


def q(s):
    return urllib.parse.quote(s, safe="")


def login(email, pw):
    return ("POST", "/auth/login", {"email": email, "password": pw}, None)


admin = json.loads(req("POST", "/auth/login", {"email": "admin@savora.com", "password": "admin123"})[1])["data"]["token"]


def users(s):
    return ("GET", "/admin/users?search=" + q(s), None, admin)


def insight(i):
    return ("GET", "/analytics/insight/" + q(i), None, None)


def prods(i):
    return ("GET", "/products/umkm/" + q(i), None, None)


# (id, fitur, jenis, request, input yang ditampilkan)
CASES = [
    ("A-TC-01", "A. Login", "Positive", login("admin@savora.com", "admin123"), "email=admin@savora.com, password=admin123"),
    ("A-TC-02", "A. Login", "Negative", login("tidakada@savora.com", "admin123"), "email=tidakada@savora.com, password=admin123"),
    ("A-TC-03", "A. Login", "Special Character", login(SQ, SQ), "email=' , password='"),
    ("A-TC-04", "A. Login", "SQL Injection", login(BOOL, BOOL), "email=' OR '1'='1' -- , password=' OR '1'='1' --"),
    ("A-TC-05", "A. Login", "SQLi tambahan (comment bypass)", login("admin@savora.com' --", "x"), "email=admin@savora.com' -- , password=x"),
    ("B-REF", "B. Cari user", "Referensi (tanpa filter)", ("GET", "/admin/users", None, admin), "(tanpa search)"),
    ("B-TC-01", "B. Cari user", "Positive", users("admin"), "search=admin"),
    ("B-TC-02", "B. Cari user", "Negative", users("tidakada"), "search=tidakada"),
    ("B-TC-03", "B. Cari user", "Special Character", users(SQ), "search='"),
    ("B-TC-04", "B. Cari user", "SQL Injection", users(BOOL), "search=' OR '1'='1' --"),
    ("B-TC-05", "B. Cari user", "SQLi tambahan (keluar dari LIKE)", users("x%' OR 1=1 --"), "search=x%' OR 1=1 --"),
    ("C-TC-01", "C. Insight UMKM", "Positive", insight("1"), "umkm_id=1"),
    ("C-TC-02", "C. Insight UMKM", "Negative", insight("999"), "umkm_id=999"),
    ("C-TC-03", "C. Insight UMKM", "Special Character", insight(SQ), "umkm_id='"),
    ("C-TC-04", "C. Insight UMKM", "SQL Injection", insight(BOOL), "umkm_id=' OR '1'='1' --"),
    ("C-TC-05", "C. Insight UMKM", "SQLi tambahan (time-based)", insight("1;SELECT pg_sleep(3)--"), "umkm_id=1;SELECT pg_sleep(3)--"),
    ("D-TC-01", "D. Produk per UMKM", "Positive", prods("1"), "umkm_id=1"),
    ("D-TC-02", "D. Produk per UMKM", "Negative", prods("999"), "umkm_id=999"),
    ("D-TC-03", "D. Produk per UMKM", "Special Character", prods(SQ), "umkm_id='"),
    ("D-TC-04", "D. Produk per UMKM", "SQL Injection", prods(BOOL), "umkm_id=' OR '1'='1' --"),
    ("D-TC-05", "D. Produk per UMKM", "SQLi tambahan (time-based)", prods("1;SELECT pg_sleep(3)--"), "umkm_id=1;SELECT pg_sleep(3)--"),
    # TC-06 (tambahan): tanda kutip MENTAH di path, tanpa spasi karena spasi tidak legal di request line
    ("C-TC-06", "C. Insight UMKM", "SQLi tambahan (kutip mentah)", ("GETRAW", "/analytics/insight/1'OR'1'='1'--", None, None), "umkm_id=1'OR'1'='1'-- (raw)"),
    ("D-TC-06", "D. Produk per UMKM", "SQLi tambahan (kutip mentah)", ("GETRAW", "/products/umkm/1'OR'1'='1'--", None, None), "umkm_id=1'OR'1'='1'-- (raw)"),
]


def records(feat, raw):
    try:
        j = json.loads(raw)
    except Exception:
        return None
    if feat.startswith("A"):
        return 1 if isinstance(j.get("data"), dict) and "token" in j["data"] else 0
    if feat.startswith("B"):
        return (j.get("data") or {}).get("total")
    if feat.startswith("C"):
        if not (isinstance(j, dict) and "ai_insight" in j):
            return None
        ks = j.get("keyword_safety") or {}
        return (f"revenue={int(j.get('total_revenue') or 0)}; unit={j.get('total_units')}; review={j.get('review_count')}; "
                f"rating={j.get('avg_rating')}; produk_terlaris={len(j.get('top_products') or [])}; "
                f"kw+={len(ks.get('top_positive') or [])}; kw-={len(ks.get('top_negative') or [])}")
    if feat.startswith("D"):
        return len(j) if isinstance(j, list) else None


out = []
for cid, feat, typ, (m, path, body, tok), shown in CASES:
    code, raw, dt = req(m, path, body, tok)
    rec = records(feat, raw)
    sql_err = any(s in raw for s in ("SQLSTATE", "syntax", "ERROR:"))
    out.append(dict(id=cid, feature=feat, type=typ, request=f"{m} /api{path}" + (f" body={json.dumps(body)}" if body else ""),
                    input=shown, status=code, seconds=dt, records=rec, sql_error_in_response=sql_err, response=mask(raw)[:300]))
    print(f"{cid:8} {code} {dt:5}s rec={rec} sqlerr={sql_err}  {shown}\n         -> {mask(raw)[:170]}")

json.dump(out, open(sys.argv[1], "w"), indent=1, ensure_ascii=False)
