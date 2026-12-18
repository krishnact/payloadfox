// Bahasa Indonesia marketing dictionary. Kunci harus identik dengan en.js —
// paritasnya dijaga oleh src/lib/i18n/i18n.test.js. Salinan disesuaikan ke
// gaya bicara developer Indonesia, bukan terjemahan kata per kata.
export default {
	meta: {
		title: 'PayloadFox — semua terhubung, ke mana saja'
	},
	nav: {
		login: 'Masuk',
		get_started: 'Mulai sekarang',
		pricing: 'Harga',
		docs: 'Dokumentasi',
		language: 'Bahasa'
	},
	footer: {
		tagline: 'PayloadFox — semua terhubung, ke mana saja.'
	},
	hero: {
		kicker: 'Gateway event universal',
		title: 'Setiap event menemukan jalurnya.',
		lead: 'PayloadFox menerima satu webhook, lalu meneruskannya ke semua destination yang perlu melihatnya — HTTP, Slack, Kafka, database Anda sendiri, bahkan layanan yang tidak punya port publik. Tahan lama, dikirim ulang saat gagal, dan bisa diputar ulang sampai ke setiap percobaan.',
		cta_primary: 'Buat board',
		cta_secondary: 'Lihat cara kerjanya',
		board_label: 'demo routing langsung, data sintetis',
		board_kicker: 'Papan sinyal',
		board_badge: 'lalu lintas sintetis',
		event_received: 'event diterima',
		delivered: 'terkirim',
		retrying: 'mencoba ulang',
		dead_letter: 'dead letter'
	},
	how: {
		kicker: 'Cara kerjanya',
		title: 'Tiga langkah, setiap saat.',
		step1_title: 'Terima',
		step1_body:
			'Satu source mengirim JSON mentah. PayloadFox memverifikasi signature-nya, menyimpan body apa adanya dalam satu transaksi bersama baris outbox, lalu menjawab 202 sebelum apa pun di hilir berjalan.',
		step2_title: 'Arahkan',
		step2_body:
			'Route mencocokkan tipe, subject, atau payload — fan-out, bersyarat, atau terfilter — dan memproses setiap destination aktif secara independen. Satu destination yang bermasalah tidak pernah menahan yang lain.',
		step3_title: 'Kirim',
		step3_body:
			'Setiap pengiriman dicoba ulang dengan backoff dan jitter, masuk ke dead letter queue saat percobaan habis, dan tetap bisa diputar ulang — satuan, massal, atau per rentang waktu — selama masa retensinya.'
	},
	tunnel: {
		kicker: 'Jalur privat',
		title: 'Menjangkau ke dalam jaringan, tanpa membuka akses keluar.',
		lead: 'Kebanyakan gateway mengharuskan destination Anda bisa diakses publik. Agent tunnel PayloadFox berjalan di dalam jaringan Anda, menghubungi server dari dalam lewat TLS, dan menjaga stream mTLS yang persisten — tanpa port masuk, sama sekali. Ia hanya bisa menjangkau alias service yang Anda daftarkan eksplisit; TCP sembarang ditolak.',
		fact1: 'Koneksi hanya ke luar — tidak ada yang mendengarkan di sisi Anda.',
		fact2: 'Allowlist per service, bukan akses ke seluruh jaringan.',
		fact3: 'Sertifikat langsung dicabut; agent yang putus menyambung kembali sendiri.',
		cloud_router: 'router cloud',
		stream_label: 'outbound TLS · stream mTLS',
		your_network: 'jaringan Anda',
		refused: 'tcp sembarang — ditolak'
	},
	connectors: {
		kicker: 'Destination',
		title: 'Enam belas jalur keluar, satu jalur masuk.'
	},
	final_cta: {
		title: 'Event pertama Anda cuma satu request.',
		lead: 'Tanpa kartu kredit. Begitu mendaftar, environment produksi langsung siap dipakai.',
		button: 'Buat board →'
	},
	login: {
		kicker: 'Sinyal siap',
		title: 'Masuk',
		lead: 'Kelola pengiriman event dari board Anda.',
		email: 'Email',
		password: 'Password',
		submit: 'Masuk',
		busy: 'Memproses…',
		switch: 'Belum punya akun?',
		switch_link: 'Buat board baru →'
	},
	signup: {
		kicker: 'Board baru',
		title: 'Buat akun Anda',
		lead: 'Sekali daftar langsung dapat organisasi, project default, dan environment produksi — siap menerima event pertama.',
		name: 'Nama Anda',
		org: 'Nama organisasi',
		email: 'Email kantor',
		password: 'Password',
		password_hint: 'Minimal 8 karakter.',
		submit: 'Buat akun',
		busy: 'Membuat…',
		switch: 'Sudah punya board?',
		switch_link: 'Masuk →'
	},
	accept_invite: {
		kicker: 'Gabung board',
		title: 'Terima undangan Anda',
		lead: 'Belum punya akun? Isi nama dan password sekarang — kalau sudah punya, cukup konfirmasi.',
		token: 'Invite token',
		name: 'Nama (khusus akun baru)',
		password: 'Password (khusus akun baru)',
		submit: 'Gabung',
		busy: 'Memproses…'
	}
};
