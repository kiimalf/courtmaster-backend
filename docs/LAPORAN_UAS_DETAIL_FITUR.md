# LAPORAN PROYEK UAS PEMROGRAMAN BACKEND PRAKTIKUM — COURTMASTER-BACKEND

**Oleh Kelompok 1:**
- **Dzakki Almaz Muhammad Rozy** (`434241053`)
- **Nabil Hakim Alfikri** (`434241055`)
- **Muhammad Reyhan Ammar** (`434241061`)

**Repository GitHub:** https://github.com/kiimalf/courtmaster-backend  
**Program Studi:** D4 Teknik Informatika — Fakultas Vokasi — Universitas Airlangga (2026)

> Dokumen ini menggabungkan rancangan sistem (dari `laporan-rancangan-sistem.pdf` yang telah disinkronkan 100% dengan implementasi kode aktual) beserta detail spesifikasi seluruh fitur dan endpoint untuk bahan penyusunan Laporan UAS Word (menyesuaikan template dari HEBAT).

---

## 1. Pembagian Tugas Kelompok

| Nama Anggota | Peran & Tanggung Jawab |
| :--- | :--- |
| **Nabil Hakim Alfikri** | **Git Master, DevOps Engineer & Court Management Domain Lead**<br>• Setup inisialisasi modul dasar, konfigurasi, dan driver basis data<br>• Docker multi-stage build & Docker Compose orchestration<br>• DDL Gelanggang & Slot, Optimistic Locking (`version`) |
| **Dzakki Almaz Muhammad Rozy** | **Security, RBAC, Rate Limiting & Community Reviews Lead**<br>• Autentikasi, Bcrypt hashing, dan proteksi Timing Attack<br>• Refresh Token Rotation & in-memory RBAC Authorization<br>• Basis data sekunder MongoDB (Review, atomic replies, helpful vote, moderasi hapus ulasan, & aggregation `$facet`/`$unwind`) |
| **Muhammad Reyhan Ammar** | **Transactions, Concurrency, Keyset Pagination & Async Worker Lead**<br>• Transaksi ACID booking & pencegahan bentrok slot (*double-booking*)<br>• Proteksi kuota harian (maks. 4 jam/user/tanggal) & penukaran booking (*swap*)<br>• Keyset pagination, CSV export RFC 4180, Transactional Outbox & Worker Asynq |

---

## 2. Pembagian Branch Git

| Anggota | Branch Git | Deskripsi Tugas Cabang |
| :--- | :--- | :--- |
| **Nabil Hakim Alfikri** | `main` | Production branch (kode stabil dan rilis) |
| | `develop` | Integration branch (setup fondasi & wiring akhir rute/service) |
| | `feat/court-management` | Fitur master data gelanggang, slot jam ketersediaan & optimistic locking |
| **Dzakki Almaz Muhammad Rozy** | `feat/auth-rbac` | Fitur otentikasi, JWT token rotation, rate limiter & otorisasi RBAC |
| | `feat/court-reviews` | Fitur ulasan gelanggang, atomic reaction, moderasi & agregasi MongoDB |
| **Muhammad Reyhan Ammar** | `feat/booking-reservation` | Fitur transaksi reservasi ACID, matchmaking sparring, keyset pagination & CSV |
| | `feat/outbox-worker` | Fitur transactional outbox pattern, dual-process runner & Asynq background worker |

---

## 3. Nama Sistem

**CourtMaster Backend API** *(Sistem Backend Reservasi Gelanggang Olahraga & Matchmaking Komunitas)*

---

## 4. Deskripsi Sistem

**CourtMaster Backend API** adalah sistem backend RESTful API yang dirancang untuk memfasilitasi pemesanan (*booking*) gelanggang olahraga (`padel`, `badminton`, `futsal`, `basketball`) serta mempertemukan para pemain dalam sesi tanding bersama (*matchmaking/sparring* komunitas). Sistem ini dibangun menggunakan **Go (Golang)** dengan framework **Fiber v2** dan menerapkan varian **Simplified Clean Architecture** (menghilangkan layer controller/handler konvensional sehingga request HTTP langsung ditangani oleh struct Service di `app/service/*_service.go`, aturan bisnis murni terisolasi di `app/service/*_rules.go`, dan akses basis data di `app/repository/`).

Untuk menjamin keandalan data transaksional, proteksi konkurensi tinggi, performa baca-tulis, serta responsivitas sistem, arsitektur backend menerapkan konsep **Polyglot Persistence**:
- **PostgreSQL 16 (via `pgx/v5` connection pool):** Basis data relasional utama untuk menjamin konsistensi **ACID** pada data pengguna, otorisasi RBAC, riwayat refresh token, data gelanggang & slot jadwal, reservasi pemesanan, sesi sparring, serta tabel Transactional Outbox & Notifikasi. Penanganan konkurensi menggunakan kombinasi *Optimistic Locking* (`version`) pada master gelanggang, atomic conditional `UPDATE` pada *Create Booking*, *Row-Level Locking* terurut (`SELECT ... ORDER BY id ASC FOR UPDATE`) pada *Swap Booking*, serta mekanisme *auto-retry* deadlock/serialization (`40001`/`40P01`) pada `TxManager.WithTx`.
- **MongoDB 7.0 (via `mongo-driver/v2`):** Basis data dokumen NoSQL sekunder untuk menyimpan ulasan (*reviews*) dan interaksi sosial. Memanfaatkan *atomic update operators* (`$push` dengan batas `$slice: -50` untuk balasan komentar, `$addToSet` untuk voting *helpful* idempoten) serta **Aggregation Pipeline** (`$match`, `$facet`, `$unwind`) untuk komputasi rata-rata rating, total ulasan, distribusi bintang 1–5, dan 5 tag terpopuler.
- **Redis 7 & Asynq Background Worker:** Menjalankan pemrosesan latar belakang (*background processing*) menggunakan **Transactional Outbox Pattern**. Event notifikasi (`booking:created`) dicatat di PostgreSQL dalam satu transaksi ACID yang sama dengan pembuatan booking, lalu diteruskan oleh `OutboxRelay` ke antrean Redis Asynq dengan Idempotency Key (`TaskID: "outbox-<id>"`) dan dieksekusi secara idempoten oleh `NotificationWorker` (dijaga `UNIQUE(outbox_id)` pada tabel `notifications`).

---

## 5. Role pada Sistem

Sistem memiliki tiga aktor pengguna (*User Roles*) yang di-seed pada `migrations/001_roles_and_permissions.sql` dan satu proses sistem latar belakang:

1. **Admin (`role_id = 1`):** Memiliki seluruh 12 permission (`court:create`, `court:manage`, `booking:create`, `booking:read`, `booking:update`, `booking:export`, `sparring:create`, `sparring:join`, `review:create`, `review:moderate`, `queue:monitor`, `outbox:manage`). Bertanggung jawab mengelola seluruh data master, memantau antrean worker (`/api/v1/admin/queue`), dan memicu retry outbox (`/api/v1/notifications/outbox/retry`).
2. **Manager / Pengelola Lapangan (`role_id = 2`):** Memiliki permission `court:create`, `court:manage`, `review:moderate`, dan `booking:read`. Bertugas menambah gelanggang baru, memperbarui tarif per jam (*Optimistic Locking*), memantau daftar reservasi, serta memoderasi/menghapus ulasan komunitas (`DELETE /api/v1/reviews/:id`).
3. **Player / Pengguna Akhir (`role_id = 3`):** Memiliki permission `booking:create`, `booking:read`, `booking:update`, `booking:export`, `sparring:create`, `sparring:join`, dan `review:create`. Dapat melihat katalog/slot, melakukan booking, swap jadwal, mengekspor riwayat (JSON/CSV), membuat/bergabung sesi sparring, serta memberi ulasan (dengan verifikasi riwayat sewa di SQL), vote helpful, membalas, atau menghapus ulasan miliknya sendiri.
4. **System / Worker (`-role=worker`):** Proses mandiri yang menjalankan `OutboxRelay` dan `NotificationWorker` Asynq untuk memproses antrean notifikasi dari Redis secara idempoten (*zero message loss*).

---

## 6. Rancangan Database (Database Schema)

### A. Database Utama: PostgreSQL 16 (`migrations/001` s.d. `006`)

1. **`roles`**: `id` (`SERIAL PK`), `name` (`VARCHAR(50) UNIQUE NOT NULL`: `admin`, `manager`, `player`).
2. **`permissions`**: `id` (`SERIAL PK`), `name` (`VARCHAR(100) UNIQUE NOT NULL`: 12 permission RBAC).
3. **`role_permissions`**: `role_id` (`INT FK -> roles.id ON DELETE CASCADE`), `permission_id` (`INT FK -> permissions.id ON DELETE CASCADE`), `PRIMARY KEY (role_id, permission_id)`.
4. **`users`**: `id` (`BIGSERIAL PK`), `username` (`VARCHAR(50) UNIQUE NOT NULL`), `name` (`VARCHAR(100) NOT NULL`), `email` (`VARCHAR(150) UNIQUE NOT NULL`), `password_hash` (`VARCHAR(255) NOT NULL`), `role_id` (`INT NOT NULL FK -> roles.id`), `daily_booking_hours` (`INT NOT NULL DEFAULT 0` — kolom rancangan awal pada DDL; di implementasi aktual kuota harian dihitung dinamis per tanggal melalui `CountUserHoursByDate`), `created_at` (`TIMESTAMPTZ`).
5. **`refresh_tokens`**: `id` (`BIGSERIAL PK`), `user_id` (`BIGINT FK -> users.id ON DELETE CASCADE`), `token_hash` (`VARCHAR(64) UNIQUE NOT NULL`), `revoked_at` (`TIMESTAMPTZ NULL`), `expires_at` (`TIMESTAMPTZ NOT NULL`), `created_at` (`TIMESTAMPTZ`).
6. **`courts`**: `id` (`BIGSERIAL PK`), `name` (`VARCHAR(100) NOT NULL`), `sport_type` (`VARCHAR(30) NOT NULL`: `padel`, `badminton`, `futsal`, `basketball`), `hourly_rate` (`NUMERIC(12,2) NOT NULL`), `version` (`INT NOT NULL DEFAULT 1`), `is_active` (`BOOLEAN NOT NULL DEFAULT TRUE`), `created_at` (`TIMESTAMPTZ`).
7. **`court_slots`**: `id` (`BIGSERIAL PK`), `court_id` (`BIGINT FK -> courts.id ON DELETE CASCADE`), `date` (`DATE NOT NULL`), `start_time` (`TIME NOT NULL`), `end_time` (`TIME NOT NULL`), `is_available` (`BOOLEAN NOT NULL DEFAULT TRUE`), `booking_id` (`BIGINT NULL`), `version` (`INT NOT NULL DEFAULT 1`), `UNIQUE (court_id, date, start_time)`.
8. **`bookings`**: `id` (`BIGSERIAL PK`), `user_id` (`BIGINT FK -> users.id`), `court_id` (`BIGINT FK -> courts.id`), `booking_code` (`VARCHAR(30) UNIQUE NOT NULL`), `date` (`DATE NOT NULL`), `total_amount` (`NUMERIC(12,2) NOT NULL`), `status` (`VARCHAR(30) NOT NULL DEFAULT 'CONFIRMED'`), `created_at` (`TIMESTAMPTZ`).
9. **`sparrings`**: `id` (`BIGSERIAL PK`), `host_id` (`BIGINT FK -> users.id`), `court_id` (`BIGINT FK -> courts.id`), `title` (`VARCHAR(150) NOT NULL`), `date` (`DATE NOT NULL`), `start_time` (`TIME NOT NULL`), `end_time` (`TIME NOT NULL`), `max_participants` (`INT NOT NULL`), `current_participants` (`INT NOT NULL DEFAULT 1`), `price_per_person` (`NUMERIC(12,2) NOT NULL`), `status` (`VARCHAR(30) NOT NULL DEFAULT 'OPEN'`), `created_at` (`TIMESTAMPTZ`).
10. **`sparring_members`**: `id` (`BIGSERIAL PK`), `sparring_id` (`BIGINT FK -> sparrings.id ON DELETE CASCADE`), `user_id` (`BIGINT FK -> users.id`), `joined_at` (`TIMESTAMPTZ`), `UNIQUE (sparring_id, user_id)`.
11. **`outbox`**: `id` (`BIGSERIAL PK`), `event_type` (`VARCHAR(50) NOT NULL`), `payload` (`JSONB NOT NULL`), `created_at` (`TIMESTAMPTZ`), `published_at` (`TIMESTAMPTZ NULL`), disertai partial index `outbox_unpublished_idx` (`WHERE published_at IS NULL`).
12. **`notifications`**: `id` (`BIGSERIAL PK`), `outbox_id` (`BIGINT UNIQUE NOT NULL`), `user_id` (`BIGINT FK -> users.id ON DELETE CASCADE`), `channel` (`VARCHAR(20) NOT NULL`), `subject` (`VARCHAR(200) NOT NULL`), `body` (`TEXT NOT NULL`), `sent_at` (`TIMESTAMPTZ`).

### B. Database Sekunder: MongoDB 7.0 (`court_reviews`)

- **Field Dokumen:** `_id` (`ObjectId`), `court_id` (`Int64`), `user_id` (`Int64`), `user_name` (`String`), `rating` (`Int32`, 1–5), `comment` (`String`), `tags` (`Array[String]`), `helpful_by` (`Array[Int64]`), `replies` (`Array[Sub-document]`, maks 50 entri via `$slice: -50`), `created_at` (`DateTime`).
- **Indeks:** Compound unique index `(court_id, user_id)` dan multikey index `(court_id, tags)`.

---

## 7. Diagram Alur Sistem (Flowchart Aktual)

### 7.1 Alur Request Utama (Simplified Clean Architecture)

```mermaid
flowchart TD
    Client["Client (Web / Mobile / Postman)"] --> Route["Fiber Router (route/route.go)"]
    Route --> Middleware["Middleware Global (RequestID, Recover, Helmet, CORS) + Proteksi (RequireJSON, RateLimit, JWT, RBAC)"]
    Middleware --> ServiceHTTP["app/service/*_service.go (HTTP Handler)"]
    ServiceHTTP --> ServiceRules["app/service/*_rules.go (Pure Business Logic)"]
    ServiceRules --> Repository["app/repository/*_repository.go (Interface DBTX)"]
    Repository --> PostgreSQL[("PostgreSQL 16 (Transaksional ACID)")]
    Repository --> MongoDB[("MongoDB 7.0 (Dokumen NoSQL)")]
    Repository --> Redis[("Redis 7 (Queue Asynq)")]
    Repository -. Hasil Data .-> ServiceHTTP
    ServiceHTTP --> ClientRes["Respons Baku: WebResponse (success, message, data, meta) / ErrorResponse (code, request_id)"]
```

**Penjelasan:** Client mengirimkan HTTP request ke Fiber Router (`route/route.go`). Request melewati rantai middleware global (`RequestID`, `Recover`, `Helmet`, `CORS`) dan middleware proteksi (`RequireJSON`, `LoginRateLimit`, `RequireAuth`, `RequirePermission`). Handler di lapisan Service mengekstrak parameter, memanggil fungsi murni di `*_rules.go` untuk validasi bisnis, lalu mendelegasikan kueri ke Repository. Repository berinteraksi dengan PostgreSQL untuk data relasional, MongoDB untuk ulasan, dan Redis untuk antrean worker, lalu mengembalikan respons baku `WebResponse` atau `ErrorResponse`.

---

### 7.2 Alur Autentikasi, JWT & Proteksi RBAC

```mermaid
flowchart TD
    subgraph Registrasi
        C1["Client"] --> SA1["Service Auth: Register"]
        SA1 --> H1["Bcrypt Hash Password (Cost 12)"]
        H1 --> P1["PostgreSQL: Insert users"]
        P1 --> R1["Respons 201 Created"]
    end

    subgraph Login
        C2["Client (identifier, password)"] --> RL["Middleware: RequireJSON + Rate Limiter (Max 5 req/menit)"]
        RL --> SA2["Service Auth: Login"]
        SA2 --> U2["Cari User di PostgreSQL (email = $1 OR username = $1)"]
        U2 -- User Ditemukan --> V1["Verify Password (Bcrypt Compare)"]
        U2 -- User Tidak Ada --> VD["Dummy Bcrypt Compare (Timing Defense)"]
        VD --> Err1["Reject 401 Unauthorized"]
        V1 -- Password Salah --> Err1
        V1 -- Password Cocok --> GJWT["Generate Access Token (15m) & Refresh Token (7d)"]
        GJWT --> ST["Simpan Hash SHA-256 Refresh Token ke PostgreSQL"]
        ST --> R2["Respons 200 OK (Tokens)"]
    end

    subgraph Akses_Endpoint_Terlindungi
        C3["Client (Header Authorization: Bearer Token)"] --> MW1["Middleware RequireAuth (Verifikasi Tanda Tangan JWT)"]
        MW1 -- Token Valid --> MW2["Middleware RequirePermission (Cek Permission in-memory RBAC)"]
        MW2 -- Izin Diberikan --> HND["Eksekusi Handler Service"]
        MW2 -- Izin Ditolak --> Err2["Reject 403 Forbidden"]
        MW1 -- Token Invalid/Expired --> Err3["Reject 401 Unauthorized"]
    end
```

**Penjelasan:** Pada saat login, pengguna mengirim `identifier` (dapat berupa `username` atau `email`). Jika pengguna tidak ditemukan di basis data, sistem tetap menjalankan komputasi *dummy hash* (*Timing Attack Defense*) sehingga durasi respon identik dan penyerang tidak dapat menebak keberadaan akun. Token refresh disimpan dalam bentuk hash SHA-256 untuk mendukung rotasi token (RTR) yang aman, sementara akses endpoint terproteksi dievaluasi *fail-closed* oleh `RequireAuth` dan `RequirePermission`.

---

### 7.3 Alur Pengelolaan Gelanggang & Ulasan (Polyglot Persistence)

```mermaid
flowchart TD
    subgraph Kelola_Gelanggang_PostgreSQL
        M1["Manager / Admin"] --> SC["Service Court: Update Hourly Rate"]
        SC --> CC["Cek Kolom version (Optimistic Locking)"]
        CC -- Version Sesuai --> UP["Update tarif & inkremen version = version + 1"]
        UP --> Res1["Respons 200 OK"]
        CC -- Version Beda/Conflict --> ErrC["Reject 409 Conflict (Data telah diubah pihak lain)"]
    end

    subgraph Tambah_Ulasan_MongoDB
        P1["Player"] --> SR["Service Review: Create Review"]
        SR --> V_PG["Cek Riwayat Booking User di PostgreSQL (HasUserBookedCourt)"]
        V_PG -- Pernah Booking --> INS_M["MongoDB: Insert ke koleksi court_reviews"]
        INS_M --> Res2["Respons 201 Created"]
        V_PG -- Belum Pernah Booking --> ErrF["Reject 403 Forbidden"]
    end

    subgraph Interaksi_dan_Moderasi_Ulasan
        P2["Player"] --> V_H["Service Review: Vote Helpful"]
        V_H --> OP_A["MongoDB: $addToSet (Idempoten, Anti Self-Vote)"]
        P3["User/Manager"] --> REP["Service Review: Reply Review"]
        REP --> OP_B["MongoDB: $push & $slice: -50 (Max 50 replies)"]
        M2["Pemilik / Moderator (review:moderate)"] --> DEL["Service Review: Delete Review"]
        DEL --> OP_C["MongoDB: DeleteOne -> 204 No Content"]
    end
```

**Penjelasan:** Pengelolaan gelanggang menggunakan mekanisme *Optimistic Locking* pada PostgreSQL agar pembaruan tarif tidak saling menimpa (*lost update*). Pada penambahan ulasan, sistem memverifikasi riwayat sewa pengguna pada gelanggang terkait di PostgreSQL terlebih dahulu sebelum menyimpan dokumen ulasan ke MongoDB, sehingga memanfaatkan keunggulan basis data relasional untuk integritas transaksi dan NoSQL untuk fleksibilitas interaksi komunitas (voting idempoten, balasan maksimal 50 entri, agregasi `$facet`/`$unwind`, serta moderasi hapus ulasan).

---

### 7.4 Alur Transaksi Reservasi (Booking ACID & Anti-Double-Booking)

```mermaid
flowchart TD
    Client["Player: Kirim Request Booking (Court ID, Slot IDs, Date)"] --> Svc["Service Booking: Validasi Input Statis & Court Aktif"]
    Svc --> TxM["Mulai Transaksi Database: TxManager.WithTx (Auto-Retry 40001/40P01)"]
    TxM --> CheckQ["CountUserHoursByDate (Maks. 4 jam/user/tanggal)"]
    CheckQ -- Melebihi Kuota --> Roll1["Rollback Transaksi: 409 Conflict (Kuota Harian Penuh)"]
    CheckQ -- Kuota Cukup --> InsertBook["INSERT INTO bookings (Generate Booking Code & Total Amount)"]
    InsertBook --> LockSlots["Atomic UPDATE court_slots SET is_available=false, booking_id=... WHERE ... AND is_available=true"]
    LockSlots -- "RowsAffected != len(slot_ids)" --> Roll2["Rollback Transaksi: 409 Conflict (Slot Sudah Dipesan)"]
    LockSlots -- Semua Slot Terkunci --> InsertOutbox["INSERT INTO outbox (event_type: booking:created, payload: JSON)"]
    InsertOutbox --> CommitTx["COMMIT TRANSAKSI (ACID Berhasil)"]
    CommitTx --> ResSuccess["Respons 201 Created (Data Booking Berhasil)"]
```

**Penjelasan:** Seluruh proses pemesanan dieksekusi dalam satu blok transaksi database ACID menggunakan `TxManager.WithTx`. Penguncian slot waktu pada `CreateBooking` dilakukan dengan atomic conditional `UPDATE` yang memastikan hanya slot dengan `is_available = true` yang dapat diklaim (sementara `SwapBooking` memakai `SELECT ... ORDER BY id ASC FOR UPDATE` bebas deadlock). Pencatatan event notifikasi ke tabel `outbox` disertakan dalam transaksi yang sama sehingga event dijamin tidak akan hilang (*Zero Message Loss*).

---

### 7.5 Alur Background Processing (Transactional Outbox Pattern & Asynq Worker)

```mermaid
flowchart TD
    subgraph Transaksi_API
        B1["Booking Berhasil"] --> OB_Table[("PostgreSQL: Tabel outbox (published_at IS NULL)")]
    end

    subgraph Outbox_Relay_Runner
        Ticker["Relay Ticker (Tiap 2000 ms)"] --> ScanOB["Scan Event Belum Terkirim (Partial Index outbox_unpublished_idx)"]
        ScanOB --> PushRedis["Enqueue ke Redis Asynq (TaskID: 'outbox-ID' & Retention 24h)"]
        PushRedis --> MarkPub["UPDATE outbox SET published_at = NOW()"]
    end

    subgraph Asynq_Background_Worker
        RedisQueue[("Redis 7: Antrean Asynq")] --> WorkerCons["Worker Consumer: HandleSendNotification"]
        WorkerCons --> CheckNotif{"INSERT INTO notifications ... ON CONFLICT (outbox_id) DO NOTHING"}
        CheckNotif -- Sudah Ada (Duplikat) --> AckDup["Skip Eksekusi (Idempoten: Tidak Ada Notifikasi Dobel)"]
        CheckNotif -- Belum Ada (Claimed) --> SendChannel["Kirim/Catat Notifikasi (Email)"]
        SendChannel --> AckSuccess["Acknowledge Task Selesai"]
    end
```

**Penjelasan:** Event yang berada di tabel `outbox` diambil secara berkala oleh `OutboxRelay` setiap 2000 ms dan dimasukkan ke antrean Redis Asynq dengan penetapan `TaskID` berbasis `outbox_id`. `NotificationWorker` yang berjalan pada proses terpisah mengonsumsi task dari Redis dan melakukan klaim idempotensi ke tabel `notifications` (`UNIQUE(outbox_id)`). Jika task pernah diproses sebelumnya, sistem mengabaikannya tanpa mengirim notifikasi ganda.

---

## 8. Fitur Sistem, Indeks Endpoint & Spesifikasi Detail

### 8.1 Ringkasan Fitur per Modul / Anggota Tim

Fitur-fitur sistem didistribusikan secara modular berdasarkan spesialisasi teknologi dan dipetakan ke masing-masing anggota tim:

#### A. Manajemen Fondasi, DevOps & Gelanggang Olahraga (Anggota 1 — Nabil Hakim Alfikri)
- **Fondasi Framework & Containerization:** Setup arsitektur Fiber v2, *Centralized Error Handling*, `slog` JSON Logger, *multi-stage* `Dockerfile`, dan orkestrasi `docker-compose.yml` (`postgres`, `mongo`, `redis`, `api`, `worker`), serta dual-process runner (`-role=api | worker | all`).
- **Katalog Gelanggang & Slot Waktu:** Pembuatan dan pembacaan master gelanggang olahraga (`padel`, `badminton`, `futsal`, `basketball`) serta jadwal slot ketersediaan per tanggal.
- **Proteksi Konkurensi Tarif:** Penerapan *Optimistic Locking* menggunakan kolom `version` untuk mencegah penimpaan perubahan tarif secara bersamaan (*lost updates*).

#### B. Keamanan, Autentikasi, RBAC & Ulasan Komunitas (Anggota 2 — Dzakki Almaz Muhammad Rozy)
- **Autentikasi & Timing Attack Defense:** Registrasi akun, login fleksibel via `identifier` (`username` atau `email`), *hashing* password Bcrypt (cost 12), serta `VerifyDummyPassword` saat pengguna tidak ditemukan.
- **Refresh Token Rotation (RTR):** Manajemen JWT Access Token (15 menit) dan Refresh Token (7 hari) yang disimpan dalam bentuk hash SHA-256 dengan pencatatan status pencabutan (`revoked_at`).
- **Otorisasi Role-Based Access Control (RBAC):** Pemuatan izin hak akses ke memori (`PermissionSet`) saat startup dengan evaluasi *fail-closed* pada `middleware.RequirePermission`.
- **Login Rate Limiter:** Pembatasan maksimal 5 percobaan login per 1 menit per IP (`429 Too Many Requests`).
- **Ulasan, Agregasi & Moderasi MongoDB:** Penambahan ulasan dengan verifikasi riwayat booking ke PostgreSQL, voting *helpful* idempoten (`$addToSet`) anti-self-vote, balasan komentar (`$push` + `$slice: -50`), agregasi `$match`/`$facet`/`$unwind`, serta penghapusan/moderasi ulasan (`DELETE /reviews/:id` dengan `review:moderate`).

#### C. Transaksi Reservasi, Sparring & Background Worker (Anggota 3 — Muhammad Reyhan Ammar)
- **Transaksi Booking ACID:** Pemesanan 1–4 slot secara atomik dengan penguncian kondisional pada `court_slots`, pencegahan *double-booking*, dan *auto-retry* error `40001`/`40P01`.
- **Proteksi Kuota Harian:** Validasi dinamis maksimal 4 jam reservasi per user per tanggal (`CountUserHoursByDate`).
- **Penukaran Booking (Swap):** Pertukaran slot terkonfirmasi menggunakan penguncian terurut `ORDER BY id ASC FOR UPDATE` bebas deadlock.
- **Komunitas Sparring (Matchmaking):** Pembuatan dan partisipasi sesi mabar dengan pembatasan kuota peserta atomik.
- **Keyset / Cursor Pagination & Content Negotiation RFC 4180:** Penelusuran riwayat booking berbasis cursor Base64 serta ekspor CSV atau JSON berdasarkan header `Accept`.
- **Transactional Outbox & Asynq Worker:** Penulisan event `booking:created` dalam transaksi yang sama, relay berkala ke Redis Asynq (`TaskID: "outbox-<id>"`), dan eksekusi idempoten ke tabel `notifications`.

---

### 8.2 Ringkasan Arsitektur & Konvensi Global

- **Base URL API:** `http://localhost:8080/api/v1`
- **Swagger UI:** `http://localhost:8080/swagger/index.html`
- **Middleware Global** ([config/app.go](file:///Users/nah/Kuliah/Projects/courtmaster-backend/config/app.go)):
  1. `requestid.New()` — Menyematkan `RequestID` unik pada setiap request (dikembalikan pada `ErrorResponse.request_id`).
  2. `recover.New()` — Menangkap panic agar server tidak crash.
  3. `helmet.New()` — Menambahkan security HTTP headers.
  4. `cors.New()` — Mengizinkan origin dari `ALLOWED_ORIGINS` (default `http://localhost:5173`) dengan method `GET,POST,PUT,PATCH,DELETE,OPTIONS`.
  5. `BodyLimit: 2 MB` & `newErrorHandler` — Penanganan error terpusat dengan struktur baku `ErrorResponse`.
- **Struktur Response Baku** ([app/model/web_response.go](file:///Users/nah/Kuliah/Projects/courtmaster-backend/app/model/web_response.go)):
  - **Sukses (`WebResponse`):** `{"success": true, "message": "...", "data": ..., "meta": ...}` (`200 OK`, `201 Created`, atau `204 No Content` tanpa body).
  - **Error (`ErrorResponse`):** `{"success": false, "code": "...", "message": "...", "errors": {...}, "request_id": "..."}`.
- **Akun Seed Default** ([migrations/002_users.sql](file:///Users/nah/Kuliah/Projects/courtmaster-backend/migrations/002_users.sql)):
  - `admin` / `AdminMaster2026` (Role: `admin`, seluruh permission)
  - `manager_central` / `ManagerPadel123` (Role: `manager`: `court:create`, `court:manage`, `review:moderate`, `booking:read`)
  - `player_budi` / `BudiMainPadel2026` (Role: `player`: `booking:*`, `sparring:*`, `review:create`)
  - `player_sari` / `SariBadminton2026` (Role: `player`)

---

### 8.3 Tabel Indeks Seluruh Endpoint API

| No | Fitur | Method | Endpoint | Auth / Permission |
| :-: | :--- | :--- | :--- | :--- |
| 1 | Healthcheck | `GET` | `/api/v1/health` | Public |
| 2 | Dokumentasi | `GET` | `/swagger/index.html` | Public *(root server)* |
| 3 | Auth | `POST` | `/api/v1/auth/register` | Public *(RequireJSON)* |
| 4 | Auth | `POST` | `/api/v1/auth/login` | Public *(RateLimit + RequireJSON)* |
| 5 | Auth | `POST` | `/api/v1/auth/refresh` | Public *(RequireJSON)* |
| 6 | Auth | `POST` | `/api/v1/auth/logout` | Bearer Token *(RequireJSON)* |
| 7 | Auth | `GET` | `/api/v1/auth/me` | Bearer Token |
| 8 | Courts | `GET` | `/api/v1/courts` | Public |
| 9 | Courts | `GET` | `/api/v1/courts/:id` | Public |
| 10 | Courts | `GET` | `/api/v1/courts/:id/slots` | Public |
| 11 | Courts | `POST` | `/api/v1/courts` | `court:create` |
| 12 | Courts | `PATCH` | `/api/v1/courts/:id/rate` *(alias `/courts/:id`)* | `court:manage` |
| 13 | Bookings | `POST` | `/api/v1/bookings` | `booking:create` |
| 14 | Bookings | `GET` | `/api/v1/bookings` *(alias `/bookings/my`)* | `booking:read` |
| 15 | Bookings | `GET` | `/api/v1/bookings/export` | `booking:export` *(Accept: text/csv)* |
| 16 | Bookings | `POST` | `/api/v1/bookings/swap` | `booking:update` |
| 17 | Sparrings | `GET` | `/api/v1/sparrings` | Public |
| 18 | Sparrings | `POST` | `/api/v1/sparrings` | `sparring:create` |
| 19 | Sparrings | `POST` | `/api/v1/sparrings/:id/join` | `sparring:join` |
| 20 | Reviews | `GET` | `/api/v1/courts/:id/reviews` | Public |
| 21 | Reviews | `GET` | `/api/v1/courts/:id/reviews/summary` | Public |
| 22 | Reviews | `POST` | `/api/v1/courts/:id/reviews` | `review:create` |
| 23 | Reviews | `POST` | `/api/v1/reviews/:id/helpful` *(alias `/courts/:id/reviews/:reviewId/helpful`)* | Bearer Token |
| 24 | Reviews | `POST` | `/api/v1/reviews/:id/replies` *(alias `/courts/:id/reviews/:reviewId/replies`)* | Bearer Token |
| 25 | Reviews | `DELETE` | `/api/v1/reviews/:id` | Pemilik / `review:moderate` |
| 26 | Notifications | `GET` | `/api/v1/notifications` *(alias `/notifications/mine`)* | Bearer Token |
| 27 | Outbox | `POST` | `/api/v1/notifications/outbox/retry` | `outbox:manage` |
| 28 | Admin | `GET` | `/api/v1/admin/queue` | `queue:monitor` |

---

### 8.4 Detail Setiap Fitur & Spesifikasi Endpoint API

---

## Fitur 1: Healthcheck & Dokumentasi Interaktif

### 1.1 Cek Kesehatan Sistem (`Healthcheck`)
- **Deskripsi Singkat:** Memeriksa kesiapan aplikasi API sekaligus menguji koneksi aktif ke PostgreSQL dan MongoDB.
- **Method & URL:** `GET /api/v1/health`
- **Role / Permission:** Public (tanpa autentikasi)
- **Parameter & Input:** Tidak ada parameter maupun request body.
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/health
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "Server, PostgreSQL, dan MongoDB berjalan prima"
}
```
- **Contoh Response Error (`503 Service Unavailable`):**
```json
{
  "success": false,
  "code": "SERVICE_UNAVAILABLE",
  "message": "PostgreSQL tidak dapat dihubungi",
  "request_id": "2c8d1f60-..."
}
```
- **Alur Teknis Backend:** Request diteruskan ke closure `healthCheck` di [route/route.go](file:///Users/nah/Kuliah/Projects/courtmaster-backend/route/route.go). Handler membuat context dengan timeout 2 detik, memanggil `pool.Ping(ctx)` ke PostgreSQL dan `mongoClient.Ping(ctx, nil)` ke MongoDB. Jika salah satu gagal, `helper.ServiceUnavailable` mengembalikan `503`; jika keduanya merespons, `helper.Success` mengembalikan `200 OK`.

---

## Fitur 2: Autentikasi, JWT Refresh Token Rotation & RBAC

Seluruh endpoint di bawah grup `/api/v1/auth` diproteksi middleware `RequireJSON` ([middleware/auth.go](file:///Users/nah/Kuliah/Projects/courtmaster-backend/middleware/auth.go)) yang mewajibkan header `Content-Type: application/json` untuk method `POST`, `PUT`, dan `PATCH`.

### 2.1 Registrasi Akun Baru (`Register`)
- **Deskripsi Singkat:** Mendaftarkan pengguna baru dengan peran `manager` atau `player` menggunakan password yang di-hash dengan Bcrypt (cost 12).
- **Method & URL:** `POST /api/v1/auth/register`
- **Role / Permission:** Public
- **Parameter & Input:**
  - **Header:** `Content-Type: application/json` (wajib)
  - **JSON Body (`RegisterRequest`):**
    - `username` (`string`, wajib): min 3, maks 50 karakter, alfanumerik (`alphanum`).
    - `name` (`string`, wajib): min 2, maks 100 karakter.
    - `email` (`string`, wajib): format email valid.
    - `password` (`string`, wajib): min 8 karakter, wajib memuat minimal 1 huruf dan 1 angka (`ValidatePasswordStrength`).
    - `role_id` (`integer`, wajib): hanya boleh `2` (`manager`) atau `3` (`player`).
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "username": "player_andi",
    "name": "Andi Wijaya",
    "email": "andi@example.com",
    "password": "Password123",
    "role_id": 3
  }'
```
- **Contoh Response Sukses (`201 Created`):**
```json
{
  "success": true,
  "message": "registrasi berhasil",
  "data": {
    "user_id": 5,
    "username": "player_andi",
    "email": "andi@example.com"
  }
}
```
- **Contoh Response Error (`422 Unprocessable Entity` / `409 Conflict` / `415 Unsupported Media Type`):**
```json
{
  "success": false,
  "code": "CONFLICT",
  "message": "email atau username sudah terdaftar",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `middleware.RequireJSON` memvalidasi `Content-Type`. `AuthService.Register` mem-parsing body JSON, memanggil `helper.ValidateStruct` (struct tags) dan `ValidatePasswordStrength` di `auth_rules.go`, memeriksa duplikasi email/username melalui `userRepo.FindByIdentifier`, melakukan hashing Bcrypt cost 12 via `helper.HashPassword`, menyimpan record ke tabel `users` via `userRepo.Create`, lalu mengembalikan `201 Created` (`RegisterResponse`).

### 2.2 Login & Penerbitan Pasangan Token (`Login`)
- **Deskripsi Singkat:** Mengautentikasi pengguna dengan `username` atau `email`, menerapkan pembatasan frekuensi login (rate limit) dan pertahanan *timing attack*, lalu menerbitkan JWT Access Token (15 menit) dan Refresh Token (7 hari).
- **Method & URL:** `POST /api/v1/auth/login`
- **Role / Permission:** Public (dibatasi `LoginRateLimit`: maks 5 request/menit per IP)
- **Parameter & Input:**
  - **Header:** `Content-Type: application/json` (wajib)
  - **JSON Body (`LoginRequest`):**
    - `identifier` (`string`, wajib): dapat diisi `username` atau `email`.
    - `password` (`string`, wajib): password akun.
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "identifier": "player_budi",
    "password": "BudiMainPadel2026"
  }'
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "login berhasil",
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "refresh_token": "9f3d2a8c...",
    "token_type": "Bearer",
    "expires_in": 900,
    "user": {
      "id": 3,
      "username": "player_budi",
      "email": "budi@gmail.com",
      "full_name": "Budi Santoso",
      "role_id": 3,
      "role_name": "player"
    }
  }
}
```
- **Contoh Response Error (`401 Unauthorized` / `422` / `429 Too Many Requests`):**
```json
{
  "success": false,
  "code": "TOO_MANY_REQUESTS",
  "message": "terlalu banyak percobaan login, coba lagi dalam satu menit",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** Request melewati `RequireJSON` dan `LoginRateLimit` ([middleware/ratelimit.go](file:///Users/nah/Kuliah/Projects/courtmaster-backend/middleware/ratelimit.go)). `AuthService.Login` memvalidasi `LoginRequest`, mencari user via `userRepo.FindByIdentifier` (`WHERE u.email = $1 OR u.username = $1`). Jika user tidak ditemukan, sistem tetap mengeksekusi `helper.VerifyDummyPassword` agar durasi respon identik (mencegah timing attack). Jika password cocok, `jwtManager.GenerateAccessToken` menerbitkan JWT 15 menit, `helper.RandomToken(32)` membuat refresh token yang di-hash `SHA-256` dan disimpan ke tabel `refresh_tokens` via `tokenRepo.Save`, lalu mengembalikan `AuthResponse`.

### 2.3 Rotasi Refresh Token (`Refresh`)
- **Deskripsi Singkat:** Memperbarui Access Token yang kedaluwarsa menggunakan Refresh Token Rotation (RTR) sehingga token lama langsung dicabut (*revoked*) setelah sekali pakai.
- **Method & URL:** `POST /api/v1/auth/refresh`
- **Role / Permission:** Public (menggunakan `refresh_token` aktif)
- **Parameter & Input:**
  - **Header:** `Content-Type: application/json` (wajib)
  - **JSON Body (`RefreshRequest`):**
    - `refresh_token` (`string`, wajib): raw refresh token dari hasil login/refresh sebelumnya.
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refresh_token": "<REFRESH_TOKEN>"}'
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "token berhasil diperbarui",
  "data": {
    "access_token": "eyJhbGciOiJIUzI1NiIs...",
    "refresh_token": "7c1b5e90..."
  }
}
```
- **Contoh Response Error (`401 Unauthorized`):**
```json
{
  "success": false,
  "code": "UNAUTHORIZED",
  "message": "refresh token tidak valid atau telah dicabut",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `AuthService.Refresh` menghitung `SHA-256` dari `req.RefreshToken`, mencari token yang belum dicabut dan belum kedaluwarsa via `tokenRepo.FindActiveByHash`, mencabut token lama (`tokenRepo.Revoke`), mengambil data user terbaru (`userRepo.FindByID`), menerbitkan Access Token & Refresh Token baru, menyimpan hash baru ke `refresh_tokens`, dan mengembalikan `RefreshResponse`.

### 2.4 Logout (`Logout`)
- **Deskripsi Singkat:** Mengakhiri sesi dan mencabut seluruh refresh token aktif milik pengguna.
- **Method & URL:** `POST /api/v1/auth/logout`
- **Role / Permission:** Bearer Token (`RequireAuth`)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>` (wajib), `Content-Type: application/json` (wajib karena grup `/auth` memakai `RequireJSON`)
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/auth/logout \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <ACCESS_TOKEN>"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "logout berhasil, seluruh sesi dicabut"
}
```
- **Contoh Response Error (`401 Unauthorized` / `415 Unsupported Media Type`):**
```json
{
  "success": false,
  "code": "UNSUPPORTED_MEDIA_TYPE",
  "message": "Content-Type wajib application/json",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `RequireJSON` memverifikasi header `Content-Type`, `RequireAuth` memvalidasi JWT dan menyimpan `AuthUser` ke `c.Locals`. `AuthService.Logout` memanggil `tokenRepo.RevokeAllUserTokens(ctx, user.ID)` untuk mengupdate kolom `revoked_at = NOW()` pada seluruh refresh token pengguna.

### 2.5 Profil Pengguna Login (`Me`)
- **Deskripsi Singkat:** Mengambil informasi identitas pengguna yang sedang login dari klaim JWT Access Token.
- **Method & URL:** `GET /api/v1/auth/me`
- **Role / Permission:** Bearer Token (`RequireAuth`)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>` (wajib)
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/auth/me \
  -H "Authorization: Bearer <ACCESS_TOKEN>"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "profil berhasil diambil",
  "data": {
    "id": 3,
    "username": "player_budi",
    "email": "budi@gmail.com",
    "full_name": "Budi Santoso",
    "role_id": 3,
    "role_name": "player"
  }
}
```
- **Contoh Response Error (`401 Unauthorized`):**
```json
{
  "success": false,
  "code": "UNAUTHORIZED",
  "message": "token autentikasi tidak ditemukan",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `RequireAuth` memverifikasi signature JWT HS256 (`jwtManager.VerifyAccessToken`) dan mengekstrak `claims.User` ke context Fiber. `AuthService.Me` membaca `helper.CurrentUser(c)` dan langsung mengembalikannya dalam envelope `WebResponse`.

---

## Fitur 3: Katalog Gelanggang Olahraga, Slot Waktu & Optimistic Locking

### 3.1 Daftar Gelanggang Olahraga (`ListCourts`)
- **Deskripsi Singkat:** Menampilkan seluruh gelanggang olahraga yang berstatus aktif, dengan opsi filter jenis olahraga.
- **Method & URL:** `GET /api/v1/courts`
- **Role / Permission:** Public
- **Parameter & Input:**
  - **Query Parameter:** `sport_type` (`string`, opsional; contoh: `padel`, `badminton`, `futsal`, `basketball`).
- **Contoh Request:**
```bash
curl -s "http://localhost:8080/api/v1/courts?sport_type=padel"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "daftar lapangan berhasil diambil",
  "data": [
    {
      "id": 1,
      "name": "Lapangan Padel A (Vinyl Pro)",
      "sport_type": "padel",
      "hourly_rate": 150000,
      "version": 1,
      "is_active": true,
      "created_at": "2026-12-08T12:00:00Z"
    }
  ]
}
```
- **Contoh Response Error (`500 Internal Server Error`):**
```json
{
  "success": false,
  "code": "INTERNAL_ERROR",
  "message": "terjadi kesalahan internal pada server",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `CourtService.ListCourts` membaca query `sport_type` dan memanggil `courtRepo.FindAll(ctx, sportType)` yang mengeksekusi query `SELECT ... FROM courts WHERE is_active = true` (dengan filter opsional `sport_type = $1`, diurutkan `id ASC`).

### 3.2 Detail Gelanggang (`GetCourtByID`)
- **Deskripsi Singkat:** Mengambil informasi rinci satu gelanggang olahraga berdasarkan ID (termasuk kolom `version` untuk keperluan Optimistic Locking).
- **Method & URL:** `GET /api/v1/courts/:id`
- **Role / Permission:** Public
- **Parameter & Input:**
  - **Path Parameter:** `id` (`integer`, wajib, ID gelanggang).
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/courts/1
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "detail lapangan berhasil diambil",
  "data": {
    "id": 1,
    "name": "Lapangan Padel A (Vinyl Pro)",
    "sport_type": "padel",
    "hourly_rate": 150000,
    "version": 1,
    "is_active": true,
    "created_at": "2026-12-08T12:00:00Z"
  }
}
```
- **Contoh Response Error (`400 Bad Request` / `404 Not Found`):**
```json
{
  "success": false,
  "code": "NOT_FOUND",
  "message": "lapangan tidak ditemukan",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `CourtService.GetCourtByID` memvalidasi path parameter via `helper.ParamID(c)` lalu memanggil `courtRepo.FindByID(ctx, id)`. Jika `pgx.ErrNoRows`, repository mengembalikan `ErrNotFound` dan service membalas `404 Not Found`.

### 3.3 Daftar Slot Jam Ketersediaan (`ListSlots`)
- **Deskripsi Singkat:** Menampilkan daftar slot jam operasional suatu gelanggang pada tanggal tertentu beserta status ketersediaannya.
- **Method & URL:** `GET /api/v1/courts/:id/slots`
- **Role / Permission:** Public
- **Parameter & Input:**
  - **Path Parameter:** `id` (`integer`, wajib, ID gelanggang).
  - **Query Parameter:** `date` (`string`, wajib, format `YYYY-MM-DD`).
- **Contoh Request:**
```bash
curl -s "http://localhost:8080/api/v1/courts/1/slots?date=2026-12-08"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "jadwal slot lapangan berhasil diambil",
  "data": [
    {
      "id": 1,
      "court_id": 1,
      "date": "2026-12-08",
      "start_time": "08:00:00",
      "end_time": "09:00:00",
      "is_available": true,
      "version": 1
    }
  ]
}
```
- **Contoh Response Error (`400 Bad Request`):**
```json
{
  "success": false,
  "code": "BAD_REQUEST",
  "message": "parameter date wajib diisi (YYYY-MM-DD)",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `CourtService.ListSlots` memvalidasi `id` dan memastikan query `date` tidak kosong, lalu memanggil `courtRepo.FindSlotsByCourtAndDate(ctx, id, date)` yang memanfaatkan composite index `idx_slots_court_date` pada tabel `court_slots` terurut berdasarkan `start_time ASC`.

### 3.4 Tambah Gelanggang Baru (`CreateCourt`)
- **Deskripsi Singkat:** Menambahkan data master gelanggang baru ke katalog.
- **Method & URL:** `POST /api/v1/courts`
- **Role / Permission:** Bearer Token + Permission `court:create` (Admin / Manager)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`, `Content-Type: application/json`
  - **JSON Body (`CreateCourtRequest`):**
    - `name` (`string`, wajib): min 3, maks 100 karakter, tidak boleh spasi saja.
    - `sport_type` (`string`, wajib): salah satu dari `padel`, `badminton`, `futsal`, `basketball`.
    - `hourly_rate` (`number`, wajib): `> 0` dan `<= 2000000` (`ValidateCourtCreation`).
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/courts \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <MANAGER_TOKEN>" \
  -d '{
    "name": "Lapangan Futsal Arena B",
    "sport_type": "futsal",
    "hourly_rate": 125000
  }'
```
- **Contoh Response Sukses (`201 Created`):**
```json
{
  "success": true,
  "message": "lapangan berhasil ditambahkan",
  "data": {
    "id": 3,
    "name": "Lapangan Futsal Arena B",
    "sport_type": "futsal",
    "hourly_rate": 125000,
    "version": 0,
    "is_active": false,
    "created_at": "2026-12-08T12:15:00Z"
  }
}
```
- **Contoh Response Error (`403 Forbidden` / `400` / `422`):**
```json
{
  "success": false,
  "code": "FORBIDDEN",
  "message": "anda tidak memiliki izin untuk aksi ini",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `RequireAuth` memvalidasi JWT dan `RequirePermission(perms, "court:create")` mengecek izin role di memori secara *fail-closed*. `CourtService.CreateCourt` memvalidasi struct dan memanggil `ValidateCourtCreation` di `court_rules.go`, lalu menyimpan ke tabel `courts` via `courtRepo.Create` dengan `version = 1` dan `is_active = true` serta `RETURNING id, created_at`.

### 3.5 Perbarui Tarif per Jam dengan Optimistic Locking (`UpdateHourlyRate`)
- **Deskripsi Singkat:** Mengubah tarif sewa per jam gelanggang menggunakan kontrol konkurensi *Optimistic Locking* (`version`) guna mencegah *lost updates* saat dua pengelola mengubah tarif bersamaan.
- **Method & URL:** `PATCH /api/v1/courts/:id/rate` *(Alias: `PATCH /api/v1/courts/:id`)*
- **Role / Permission:** Bearer Token + Permission `court:manage` (Admin / Manager)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`, `Content-Type: application/json`
  - **Path Parameter:** `id` (`integer`, wajib, ID gelanggang)
  - **JSON Body (`UpdateHourlyRateRequest`):**
    - `hourly_rate` (`number`, wajib): `> 0` dan `<= 2000000`
    - `version` (`integer`, wajib): `> 0` (nilai `version` terakhir yang dilihat client)
- **Contoh Request:**
```bash
curl -X PATCH http://localhost:8080/api/v1/courts/3/rate \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <MANAGER_TOKEN>" \
  -d '{
    "hourly_rate": 175000,
    "version": 1
  }'
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "tarif lapangan berhasil diupdate"
}
```
- **Contoh Response Error (`409 Conflict` saat version basi / `404` / `403` / `422`):**
```json
{
  "success": false,
  "code": "CONFLICT",
  "message": "gagal update tarif: data lapangan telah dimodifikasi oleh pengguna lain, silakan refresh",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** Setelah lolos `RequireAuth` & `RequirePermission("court:manage")`, `CourtService.UpdateHourlyRate` memastikan gelanggang ada via `FindByID` (`404` jika tidak ada), lalu memanggil `courtRepo.UpdateHourlyRateOptimistic`. Query SQL `UPDATE courts SET hourly_rate = $1, version = version + 1 WHERE id = $2 AND version = $3` dijalankan. Jika `RowsAffected() == 0` (karena `version` telah berubah oleh transaksi lain), repository mengembalikan `ErrConflict` dan service membalas `409 Conflict`.

---

## Fitur 4: Transaksi Reservasi ACID, Swap Slot, Keyset Pagination & Export CSV

### 4.1 Buat Reservasi Lapangan (`CreateBooking`)
- **Deskripsi Singkat:** Memesan 1–4 slot jam secara atomik dalam satu transaksi ACID PostgreSQL (anti double-booking, proteksi kuota maksimal 4 jam/hari per pengguna, auto-retry deadlock, dan pencatatan event ke tabel `outbox`).
- **Method & URL:** `POST /api/v1/bookings`
- **Role / Permission:** Bearer Token + Permission `booking:create` (Admin / Player)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`, `Content-Type: application/json`
  - **JSON Body (`CreateBookingRequest`):**
    - `court_id` (`integer`, wajib, `> 0`)
    - `date` (`string`, wajib, format `YYYY-MM-DD`, tidak boleh tanggal lampau)
    - `slot_ids` (`array[integer]`, wajib, min 1 item, maks 4 item, tiap ID `> 0`, tidak boleh duplikat)
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/bookings \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <PLAYER_TOKEN>" \
  -d '{
    "court_id": 1,
    "date": "2026-12-08",
    "slot_ids": [1, 2]
  }'
```
- **Contoh Response Sukses (`201 Created`):**
```json
{
  "success": true,
  "message": "booking berhasil dibuat",
  "data": {
    "id": 1,
    "user_id": 3,
    "court_id": 1,
    "booking_code": "CM-1796731742-fda9542aa064",
    "date": "2026-12-08",
    "total_amount": 300000,
    "status": "CONFIRMED",
    "created_at": "2026-12-08T12:09:02Z"
  }
}
```
- **Contoh Response Error (`409 Conflict` slot sudah terisi / kuota > 4 jam):**
```json
{
  "success": false,
  "code": "CONFLICT",
  "message": "slot jam telah dipesan pengguna lain, silakan pilih slot lain",
  "request_id": "..."
}
```
- **Alur Teknis Backend:**
  1. `RequireAuth` & `RequirePermission("booking:create")`.
  2. `BookingService.CreateBooking` menjalankan `ValidateBookingRequest` statis (tanggal, panjang slot 1–4, tidak duplikat) dan mengecek keaktifan gelanggang via `courtRepo.FindByID`.
  3. Membuka transaksi ACID via `txManager.WithTx` (yang otomatis melakukan retry jika terjadi PostgreSQL error `40001` serialization failure atau `40P01` deadlock).
  4. Di dalam transaksi: menghitung jam terpakai user pada tanggal tersebut via `bookingRepo.CountUserHoursByDate` (`COUNT(cs.id)` dari slot booking `CONFIRMED`) dan memvalidasi total `existingBookedHours + len(slotIDs) <= 4` (`409` jika melampaui).
  5. Menyimpan baris baru di `bookings` (`bookingRepo.Create`) dengan kode unik `CM-<unix>-<hex>`.
  6. Mengunci dan mengklaim slot secara atomik via `bookingRepo.LockAndAssignSlots`: `UPDATE court_slots SET is_available = false, booking_id = $1, version = version + 1 WHERE court_id = $2 AND date = $3 AND id = ANY($4) AND is_available = true`. Jika `RowsAffected() != len(slotIDs)`, transaksi di-rollback (`409 Conflict`).
  7. Mencatat event `booking:created` ke tabel `outbox` dalam transaksi yang sama (`outboxRepo.CreateTx`) sehingga dijamin *zero message loss*.

### 4.2 Riwayat Booking (Keyset Pagination & Export CSV RFC 4180) (`ListUserBookings`)
- **Deskripsi Singkat:** Mengambil riwayat booking milik pengguna dengan Keyset/Cursor Pagination (Base64 `created_at|id`) untuk performa tinggi tanpa `OFFSET`, serta mendukung Content Negotiation untuk ekspor file CSV.
- **Method & URL:**
  - `GET /api/v1/bookings` (Permission: `booking:read`)
  - `GET /api/v1/bookings/my` *(Alias, Permission: `booking:read`)*
  - `GET /api/v1/bookings/export` *(Permission: `booking:export`)*
- **Role / Permission:** Bearer Token + `booking:read` (atau `booking:export` pada `/bookings/export`)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>` (wajib), `Accept` (`application/json` atau `text/csv`, opsional, default `application/json`)
  - **Query Parameter:**
    - `cursor` (`string`, opsional): token Base64 `next_cursor` dari halaman sebelumnya.
    - `limit` (`integer`, opsional): jumlah data per halaman (default `10`, maksimal `100`).
- **Contoh Request (JSON Keyset Pagination):**
```bash
curl -s "http://localhost:8080/api/v1/bookings?limit=1" \
  -H "Authorization: Bearer <PLAYER_TOKEN>" \
  -H "Accept: application/json"
```
- **Contoh Request (Export CSV RFC 4180):**
```bash
curl -s "http://localhost:8080/api/v1/bookings/export?limit=100" \
  -H "Authorization: Bearer <PLAYER_TOKEN>" \
  -H "Accept: text/csv" -D -
```
- **Contoh Response Sukses JSON (`200 OK`):**
```json
{
  "success": true,
  "message": "riwayat booking berhasil diambil",
  "data": [
    {
      "id": 3,
      "user_id": 3,
      "court_id": 1,
      "booking_code": "CM-1796731742-92a8df9c29af",
      "date": "2026-12-08",
      "total_amount": 150000,
      "status": "CONFIRMED",
      "created_at": "2026-12-08T12:09:02Z"
    }
  ],
  "meta": {
    "limit": 1,
    "next_cursor": "MTc5NjczMTc0Mjc4OTgxMTAwMHwz",
    "has_more": true
  }
}
```
- **Contoh Response Sukses CSV (`200 OK`, `Content-Type: text/csv; charset=utf-8`):**
```csv
id,booking_code,court_id,date,total_amount,status,created_at
3,CM-1796731742-92a8df9c29af,1,2026-12-08,150000.00,CONFIRMED,2026-12-08T12:09:02Z
```
- **Contoh Response Error (`400 Bad Request` / `406 Not Acceptable`):**
```json
{
  "success": false,
  "code": "NOT_ACCEPTABLE",
  "message": "format yang diminta tidak didukung, pilih: application/json, text/csv",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `BookingService.ListUserBookings` mem-parsing `cursor` dan `limit` via `helper.ParseCursorQuery`, lalu melakukan Content Negotiation lewat `helper.Negotiate(c, FormatJSON, FormatCSV)`. Repository mengambil `limit + 1` baris via `FindBookingsKeyset` (memanfaatkan index `(user_id, created_at DESC, id DESC)`) untuk mendeteksi `has_more` tanpa query `COUNT(*)`. Jika format `text/csv`, `helper.WriteBookingsCSV` menulis header `Content-Disposition: attachment; filename="bookings.csv"` dan stream CSV RFC 4180; jika `application/json`, menghasilkan `next_cursor` Base64 dan mengembalikan `helper.SuccessCursor`.

### 4.3 Penukaran Slot Jadwal Booking (`SwapBooking`)
- **Deskripsi Singkat:** Menukar satu slot jam yang sudah dibooking ke slot lain yang tersedia pada gelanggang dan tanggal yang sama secara bebas deadlock.
- **Method & URL:** `POST /api/v1/bookings/swap`
- **Role / Permission:** Bearer Token + Permission `booking:update` (Admin / Player)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`, `Content-Type: application/json`
  - **JSON Body (`SwapBookingRequest`):**
    - `booking_id` (`integer`, wajib, `> 0`)
    - `court_id` (`integer`, wajib, `> 0`)
    - `date` (`string`, wajib, `YYYY-MM-DD`, bukan masa lampau)
    - `old_slot_id` (`integer`, wajib, `> 0`)
    - `new_slot_id` (`integer`, wajib, `> 0`, tidak boleh sama dengan `old_slot_id`)
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/bookings/swap \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <PLAYER_TOKEN>" \
  -d '{
    "booking_id": 1,
    "court_id": 1,
    "date": "2026-12-08",
    "old_slot_id": 1,
    "new_slot_id": 3
  }'
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "slot booking berhasil ditukar"
}
```
- **Contoh Response Error (`403` / `404` / `409 Conflict`):**
```json
{
  "success": false,
  "code": "CONFLICT",
  "message": "slot baru sudah terisi, silakan pilih slot lain",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `BookingService.SwapBooking` memvalidasi input lewat `ValidateSwapRequest`, lalu membuka transaksi ACID (`txManager.WithTx`). Di dalam transaksi: memeriksa keberadaan booking (`FindByID`), kepemilikan (`booking.UserID == user.ID` -> `403` jika bukan), status `CONFIRMED`, serta kesesuaian `court_id` dan `date`. Selanjutnya `bookingRepo.SwapSlots` mengurutkan kedua ID slot (`firstID < secondID`) lalu mengeksekusi `SELECT id FROM court_slots WHERE id IN ($1, $2) AND court_id = $3 AND date = $4 ORDER BY id ASC FOR UPDATE` agar penguncian selalu konsisten (bebas deadlock), melepaskan `old_slot_id`, dan mengklaim `new_slot_id` jika `is_available = true`.

---

## Fitur 5: Komunitas Sparring / Mabar

### 5.1 Daftar Sesi Sparring Terbuka (`ListSparrings`)
- **Deskripsi Singkat:** Mengambil daftar seluruh sesi tanding bersama (sparring/mabar) yang masih berstatus `OPEN`.
- **Method & URL:** `GET /api/v1/sparrings`
- **Role / Permission:** Public
- **Parameter & Input:** Tidak ada parameter maupun request body.
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/sparrings
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "daftar sesi sparring terbuka berhasil diambil",
  "data": [
    {
      "id": 1,
      "host_id": 3,
      "court_id": 1,
      "title": "Mabar Padel Sore Santai",
      "date": "2026-12-08",
      "start_time": "18:00:00",
      "end_time": "20:00:00",
      "max_participants": 4,
      "current_participants": 1,
      "price_per_person": 50000,
      "status": "OPEN",
      "created_at": "2026-12-08T12:10:00Z"
    }
  ]
}
```
- **Contoh Response Error (`500 Internal Server Error`):** `ErrorResponse` dengan `code: "INTERNAL_ERROR"`.
- **Alur Teknis Backend:** `BookingService.ListSparrings` memanggil `bookingRepo.FindAllOpenSparrings` yang melakukan query `WHERE status = 'OPEN'` memanfaatkan partial index `idx_sparrings_open`.

### 5.2 Buat Sesi Sparring Baru (`CreateSparring`)
- **Deskripsi Singkat:** Membuat sesi sparring komunitas baru dan otomatis mencatat pembuat sesi sebagai peserta pertama (`current_participants = 1`).
- **Method & URL:** `POST /api/v1/sparrings`
- **Role / Permission:** Bearer Token + Permission `sparring:create` (Admin / Player)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`, `Content-Type: application/json`
  - **JSON Body (`CreateSparringRequest`):**
    - `court_id` (`integer`, wajib, `> 0`)
    - `title` (`string`, wajib, min 5, maks 150 karakter)
    - `date` (`string`, wajib, `YYYY-MM-DD`, tidak boleh masa lampau)
    - `start_time` (`string`, wajib, `HH:MM`)
    - `end_time` (`string`, wajib, `HH:MM`, harus setelah `start_time`)
    - `max_participants` (`integer`, wajib, min 2, maks 20)
    - `price_per_person` (`number`, wajib, `>= 0`)
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/sparrings \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <PLAYER_TOKEN>" \
  -d '{
    "court_id": 1,
    "title": "Mabar Padel Sore Santai",
    "date": "2026-12-08",
    "start_time": "18:00",
    "end_time": "20:00",
    "max_participants": 4,
    "price_per_person": 50000
  }'
```
- **Contoh Response Sukses (`201 Created`):**
```json
{
  "success": true,
  "message": "sesi sparring berhasil dibuka",
  "data": {
    "id": 1,
    "host_id": 3,
    "court_id": 1,
    "title": "Mabar Padel Sore Santai",
    "date": "2026-12-08",
    "start_time": "18:00",
    "end_time": "20:00",
    "max_participants": 4,
    "current_participants": 1,
    "price_per_person": 50000,
    "status": "OPEN",
    "created_at": "2026-12-08T12:10:00Z"
  }
}
```
- **Contoh Response Error (`400` / `404` / `422`):**
```json
{
  "success": false,
  "code": "BAD_REQUEST",
  "message": "waktu selesai sparring harus setelah waktu mulai",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `BookingService.CreateSparring` memvalidasi keberadaan gelanggang (`courtRepo.FindByID`), menjalankan `ValidateSparringCreation` dan `ValidateSparringSchedule` di `booking_rules.go`, lalu di dalam `txManager.WithTx` memanggil `bookingRepo.CreateSparring` untuk menyisipkan record ke `sparrings` dan mendaftarkan host ke `sparring_members`.

### 5.3 Bergabung ke Sesi Sparring (`JoinSparring`)
- **Deskripsi Singkat:** Mendaftarkan pengguna ke sesi sparring yang masih `OPEN` secara atomik; jika kuota terpenuhi status sesi otomatis berubah menjadi `FULL`.
- **Method & URL:** `POST /api/v1/sparrings/:id/join`
- **Role / Permission:** Bearer Token + Permission `sparring:join` (Admin / Player)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`
  - **Path Parameter:** `id` (`integer`, wajib, ID sesi sparring)
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/sparrings/1/join \
  -H "Authorization: Bearer <PLAYER2_TOKEN>"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "berhasil bergabung ke sesi sparring"
}
```
- **Contoh Response Error (`404` / `409 Conflict`):**
```json
{
  "success": false,
  "code": "CONFLICT",
  "message": "tidak dapat bergabung: kuota penuh, sesi ditutup, atau Anda sudah terdaftar",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `BookingService.JoinSparring` memvalidasi `id` dan memastikan sesi ada (`FindSparringByID`), lalu menjalankan `bookingRepo.JoinSparringAtomic` dalam `txManager.WithTx`. Constraint `UNIQUE (sparring_id, user_id)` pada `sparring_members` dan kondisi `current_participants < max_participants AND status = 'OPEN'` memastikan anti-duplikasi dan anti-overbooking saat akses konkuren.

---

## Fitur 6: Ulasan, Rating Agregasi, Voting & Moderasi (MongoDB Polyglot)

Data ulasan disimpan di koleksi `court_reviews` pada **MongoDB 7.0** dengan indeks unik `(court_id, user_id)` dan multikey index `(court_id, tags)`.

### 6.1 Daftar Ulasan Gelanggang (`ListReviews`)
- **Deskripsi Singkat:** Mengambil seluruh ulasan beserta daftar vote helpful dan balasan komentar untuk satu gelanggang.
- **Method & URL:** `GET /api/v1/courts/:id/reviews`
- **Role / Permission:** Public
- **Parameter & Input:** Path parameter `id` (`integer`, wajib, ID gelanggang).
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/courts/1/reviews
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "daftar ulasan berhasil diambil",
  "data": [
    {
      "id": "6b17f362c95ef4d0d53752f3",
      "court_id": 1,
      "user_id": 3,
      "user_name": "Budi Santoso",
      "rating": 5,
      "comment": "Lapangan padel sangat nyaman dan bersih",
      "tags": ["bersih", "vinyl-pro"],
      "helpful_by": [4],
      "replies": [],
      "created_at": "2026-12-08T12:12:00Z"
    }
  ]
}
```
- **Contoh Response Error (`400 Bad Request`):** `ErrorResponse` dengan `code: "BAD_REQUEST"`.
- **Alur Teknis Backend:** `ReviewService.ListReviews` memvalidasi `id` via `helper.ParamID` dan memanggil `reviewRepo.FindByCourtID` yang melakukan query `Find` pada MongoDB `court_reviews` diurutkan `created_at: -1`.

### 6.2 Ringkasan Agregasi Rating & Top Tags (`GetCourtSummary`)
- **Deskripsi Singkat:** Menghitung rata-rata rating, total ulasan, distribusi bintang 1–5, dan 5 tag terpopuler menggunakan MongoDB Aggregation Pipeline (`$match`, `$facet`, `$unwind`).
- **Method & URL:** `GET /api/v1/courts/:id/reviews/summary`
- **Role / Permission:** Public
- **Parameter & Input:** Path parameter `id` (`integer`, wajib, ID gelanggang).
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/courts/1/reviews/summary
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "ringkasan ulasan berhasil diambil",
  "data": {
    "court_id": 1,
    "average_rating": 5,
    "total_reviews": 1,
    "distribution": {
      "1": 0,
      "2": 0,
      "3": 0,
      "4": 0,
      "5": 1
    },
    "top_tags": [
      { "tag": "bersih", "total": 1 },
      { "tag": "vinyl-pro", "total": 1 }
    ]
  }
}
```
- **Contoh Response Error (`400 Bad Request`):** `ErrorResponse` dengan `code: "BAD_REQUEST"`.
- **Alur Teknis Backend:** `ReviewService.GetCourtSummary` memanggil `reviewRepo.GetCourtSummary` yang mengeksekusi pipeline agregasi MongoDB: tahap `$match` menyaring `court_id`, lalu `$facet` menjalankan 3 cabang paralel: `stats` (`$group` rata-rata & jumlah), `distribution` (`$group` per nilai rating 1–5), dan `top_tags` (`$unwind: "$tags"` -> `$group` -> `$sort` -> `$limit: 5`), kemudian membulatkan `average_rating` 2 desimal.

### 6.3 Tambah Ulasan Gelanggang (`CreateReview`)
- **Deskripsi Singkat:** Menulis ulasan dan rating ke MongoDB setelah memverifikasi secara lintas-database (PostgreSQL) bahwa pengguna memang pernah menyewa gelanggang tersebut.
- **Method & URL:** `POST /api/v1/courts/:id/reviews`
- **Role / Permission:** Bearer Token + Permission `review:create` (Admin / Player)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`, `Content-Type: application/json`
  - **Path Parameter:** `id` (`integer`, wajib, ID gelanggang)
  - **JSON Body (`CreateReviewRequest`):**
    - `rating` (`integer`, wajib, min `1`, maks `5`)
    - `comment` (`string`, wajib, min `5`, maks `500` karakter; bebas kata terlarang `judi`, `slot`, `promo gratis`, `wa.me`)
    - `tags` (`array[string]`, opsional, maks `5` item)
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/courts/1/reviews \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <PLAYER_TOKEN>" \
  -d '{
    "rating": 5,
    "comment": "Lapangan padel sangat nyaman dan bersih",
    "tags": ["bersih", "vinyl-pro"]
  }'
```
- **Contoh Response Sukses (`201 Created`):**
```json
{
  "success": true,
  "message": "ulasan berhasil ditambahkan",
  "data": {
    "id": "6b17f362c95ef4d0d53752f3",
    "court_id": 1,
    "user_id": 3,
    "user_name": "Budi Santoso",
    "rating": 5,
    "comment": "Lapangan padel sangat nyaman dan bersih",
    "tags": ["bersih", "vinyl-pro"],
    "helpful_by": [],
    "replies": [],
    "created_at": "2026-12-08T12:12:00Z"
  }
}
```
- **Contoh Response Error (`403 Forbidden` belum pernah booking / `409 Conflict` sudah pernah ulas):**
```json
{
  "success": false,
  "code": "FORBIDDEN",
  "message": "anda hanya dapat memberikan ulasan pada gelanggang yang pernah anda sewa",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `ReviewService.CreateReview` memvalidasi struct dan kata terlarang lewat `ValidateReviewInput` (`review_rules.go`). Kemudian memanggil `bookingRepo.HasUserBookedCourt` ke PostgreSQL (`403` jika belum pernah sewa). Jika valid, dokumen disisipkan ke MongoDB `court_reviews` lewat `reviewRepo.Create`; unique index `(court_id, user_id)` memblokir ulasan ganda menjadi `409 Conflict`.

### 6.4 Vote Bermanfaat pada Ulasan (`VoteHelpful`)
- **Deskripsi Singkat:** Memberikan upvote bermanfaat pada ulasan secara idempoten (`$addToSet`) dengan proteksi anti-self-vote.
- **Method & URL:**
  - `POST /api/v1/reviews/:id/helpful`
  - `POST /api/v1/courts/:id/reviews/:reviewId/helpful` *(Alias)*
- **Role / Permission:** Bearer Token (`RequireAuth`)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`
  - **Path Parameter:** `id` (ObjectId string pada `/reviews/:id/helpful`), atau `id` (`integer` Court ID) + `reviewId` (ObjectId string pada route alias).
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/reviews/6b17f362c95ef4d0d53752f3/helpful \
  -H "Authorization: Bearer <PLAYER2_TOKEN>"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "vote bermanfaat berhasil dicatat"
}
```
- **Contoh Response Error (`400 Bad Request` self-vote / `404 Not Found`):**
```json
{
  "success": false,
  "code": "BAD_REQUEST",
  "message": "pembuat ulasan dilarang memberikan upvote pada ulasannya sendiri",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `ReviewService.VoteHelpful` (atau wrapper `VoteCourtReviewHelpful`) mencari dokumen ulasan di MongoDB (`FindByID`), memanggil `ValidateHelpfulVote(rev.UserID, user.ID)` untuk menolak self-vote (`400`), lalu menjalankan update atomik `$addToSet: {"helpful_by": user.ID}` sehingga vote ulang oleh user yang sama bersifat idempoten.

### 6.5 Tambah Balasan Ulasan (`AddReply`)
- **Deskripsi Singkat:** Menambahkan balasan komentar pada dokumen ulasan menggunakan operator `$push` atomik dengan pembatasan 50 balasan terbaru (`$slice: -50`).
- **Method & URL:**
  - `POST /api/v1/reviews/:id/replies`
  - `POST /api/v1/courts/:id/reviews/:reviewId/replies` *(Alias)*
- **Role / Permission:** Bearer Token (`RequireAuth`)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`, `Content-Type: application/json`
  - **Path Parameter:** `id` (Review ID) atau `id` (Court ID) + `reviewId` (Review ID)
  - **JSON Body (`AddReplyRequest`):**
    - `comment` (`string`, wajib, min `2`, maks `300` karakter; dicek filter spam `ValidateReplyInput`).
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/reviews/6b17f362c95ef4d0d53752f3/replies \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <MANAGER_TOKEN>" \
  -d '{"comment": "Terima kasih atas ulasannya!"}'
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "balasan berhasil ditambahkan",
  "data": {
    "user_id": 2,
    "user_name": "Manager Central Arena",
    "comment": "Terima kasih atas ulasannya!",
    "created_at": "2026-12-08T12:14:00Z"
  }
}
```
- **Contoh Response Error (`400` / `404` / `422`):** `ErrorResponse` sesuai kode error validasi atau tidak ditemukan.
- **Alur Teknis Backend:** `ReviewService.AddReply` memvalidasi input dan kata terlarang (`ValidateReplyInput`), lalu memanggil `reviewRepo.AddReply` yang mengeksekusi `UpdateOne` MongoDB dengan `$push: {"replies": {"$each": [reply], "$slice": -50}}`.

### 6.6 Hapus & Moderasi Ulasan (`DeleteReview`)
- **Deskripsi Singkat:** Menghapus ulasan dari MongoDB; pemilik ulasan dapat menghapus ulasannya sendiri, sedangkan Admin/Manager dapat memoderasi dan menghapus ulasan siapa pun menggunakan permission `review:moderate`.
- **Method & URL:** `DELETE /api/v1/reviews/:id`
- **Role / Permission:** Bearer Token (Pemilik ulasan ATAU permission `review:moderate`)
- **Parameter & Input:**
  - **Header:** `Authorization: Bearer <access_token>`
  - **Path Parameter:** `id` (`string`, wajib, MongoDB ObjectId hex ulasan)
- **Contoh Request:**
```bash
curl -X DELETE http://localhost:8080/api/v1/reviews/6b17f362c95ef4d0d53752f3 \
  -H "Authorization: Bearer <MANAGER_TOKEN>"
```
- **Contoh Response Sukses (`204 No Content`):** Tidak ada response body.
- **Contoh Response Error (`403 Forbidden` / `404 Not Found`):**
```json
{
  "success": false,
  "code": "FORBIDDEN",
  "message": "hanya pemilik ulasan atau moderator yang dapat menghapus ulasan",
  "request_id": "..."
}
```
- **Alur Teknis Backend:** `ReviewService.DeleteReview` memeriksa izin moderasi lewat `s.perms.Can(user.RoleName, "review:moderate")`. Nilai boolean `anyOwner` diteruskan ke `reviewRepo.Delete`. Jika `anyOwner == false`, filter `DeleteOne` menyertakan `"user_id": user.ID`; bila `DeletedCount == 0`, repository mengecek `CountDocuments` untuk membedakan `ErrNotFound` (`404`) dan `ErrNotOwner` (`403`).

---

## Fitur 7: Notifikasi Asinkron (Transactional Outbox & Asynq Worker) & Monitoring Admin

### Cara Kerja Background Processing (OutboxRelay & NotificationWorker)
1. Saat `CreateBooking` sukses, event `booking:created` ditulis ke tabel PostgreSQL `outbox` (`published_at IS NULL`) dalam transaksi ACID yang sama.
2. Proses worker ([worker.go](file:///Users/nah/Kuliah/Projects/courtmaster-backend/worker.go)) menjalankan `OutboxRelay.Run` setiap `RELAY_INTERVAL_MS` (default `2000 ms`) untuk memindai event via partial index `outbox_unpublished_idx`, lalu mengirimkannya ke antrean Redis Asynq dengan `asynq.TaskID("outbox-<id>")` (mencegah duplikasi enqueue) dan mengisi `published_at = NOW()`.
3. `NotificationWorker.HandleSendNotification` mengonsumsi task dari Redis, mengklaim idempotensi di PostgreSQL melalui `INSERT INTO notifications ... ON CONFLICT (outbox_id) DO NOTHING`, lalu mencatat/mengirim notifikasi sehingga tidak pernah terjadi pengiriman ganda.

### 7.1 Riwayat Notifikasi Pengguna (`ListNotifications`)
- **Deskripsi Singkat:** Mengambil daftar notifikasi yang telah diproses oleh Asynq background worker untuk pengguna yang sedang login.
- **Method & URL:**
  - `GET /api/v1/notifications`
  - `GET /api/v1/notifications/mine` *(Alias)*
- **Role / Permission:** Bearer Token (`RequireAuth`)
- **Parameter & Input:** Header `Authorization: Bearer <access_token>`.
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/notifications \
  -H "Authorization: Bearer <PLAYER_TOKEN>"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "daftar notifikasi berhasil diambil",
  "data": [
    {
      "id": 1,
      "outbox_id": 1,
      "user_id": 3,
      "channel": "EMAIL",
      "subject": "Konfirmasi Pemesanan Lapangan CM-1796731742-fda9542aa064",
      "body": "Booking Anda sebesar Rp 150000.00 untuk tanggal 2026-12-08 berhasil dikonfirmasi.",
      "sent_at": "2026-12-08T12:09:04Z"
    }
  ]
}
```
- **Contoh Response Error (`401 Unauthorized`):** `ErrorResponse` dengan `code: "UNAUTHORIZED"`.
- **Alur Teknis Backend:** `NotificationService.ListNotifications` mengambil `user.ID` dari JWT context lalu memanggil `notifRepo.FindByUserID(ctx, user.ID)` terurut berdasarkan `sent_at DESC`.

### 7.2 Trigger Relay Outbox Manual (`RetryOutbox`)
- **Deskripsi Singkat:** Memicu secara manual pengiriman event `outbox` yang masih tertunda ke antrean Redis Asynq.
- **Method & URL:** `POST /api/v1/notifications/outbox/retry`
- **Role / Permission:** Bearer Token + Permission `outbox:manage` (Admin Only)
- **Parameter & Input:** Header `Authorization: Bearer <access_token>`.
- **Contoh Request:**
```bash
curl -X POST http://localhost:8080/api/v1/notifications/outbox/retry \
  -H "Authorization: Bearer <ADMIN_TOKEN>"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "relay outbox berhasil dijalankan",
  "data": {
    "published": 0
  }
}
```
- **Contoh Response Error (`401 Unauthorized` / `403 Forbidden`):** `ErrorResponse` dengan `code: "FORBIDDEN"`.
- **Alur Teknis Backend:** Setelah lolos `RequireAuth` dan `RequirePermission("outbox:manage")`, `NotificationService.RetryOutbox` memanggil `s.relay.PublishPending(ctx)` yang menarik batch event `published_at IS NULL` dari PostgreSQL, men-enqueue ke Asynq dengan `TaskID("outbox-<id>")`, dan menandai `published_at = NOW()`.

### 7.3 Monitoring Antrean Worker & Outbox (`GetQueueStats`)
- **Deskripsi Singkat:** Memantau jumlah event outbox yang belum terpublikasi di PostgreSQL dan metrik antrean task Asynq di Redis.
- **Method & URL:** `GET /api/v1/admin/queue`
- **Role / Permission:** Bearer Token + Permission `queue:monitor` (Admin Only)
- **Parameter & Input:** Header `Authorization: Bearer <access_token>`.
- **Contoh Request:**
```bash
curl -s http://localhost:8080/api/v1/admin/queue \
  -H "Authorization: Bearer <ADMIN_TOKEN>"
```
- **Contoh Response Sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "statistik antrean berhasil diambil",
  "data": {
    "pending_outbox": 0,
    "asynq_queue": {
      "active": 0,
      "pending": 0,
      "scheduled": 0,
      "retry": 0,
      "archived": 0,
      "completed": 2,
      "size": 2
    }
  }
}
```
- **Contoh Response Error (`401 Unauthorized` / `403 Forbidden`):** `ErrorResponse` dengan `code: "FORBIDDEN"`.
- **Alur Teknis Backend:** Grup `/admin` diproteksi `RequireAuth` & `RequirePermission("queue:monitor")`. `NotificationService.GetQueueStats` menghitung outbox tertunda via `outboxRepo.CountPending(ctx)` di PostgreSQL dan membaca statistik Redis Asynq via `inspector.GetQueueInfo("default")`. Apabila Redis sedang tidak dapat dihubungi, endpoint tetap mengembalikan `200 OK` secara parsial dengan `asynq_queue: null` agar monitoring PostgreSQL tetap berjalan.
