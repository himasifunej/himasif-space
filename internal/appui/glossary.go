package appui

// glossary is the one list of words for what Space shows, in the app,
// the Panduan guides (internal/guides) and notifications (audit 1.0.1
// "Glosarium"; F11, F38–F40, T-01–T-10, H-06, D-01, D-02). TestGlossary
// keeps the words to avoid out of UI text. Product words kept on purpose:
// Space, Ping, Ace, Medhum, Board, Jobdesk, ACC (Medhum only). "Jobdesk
// saya" stays the page and its link's name (owner decision, 1.0.3).
var glossary = []glossaryTerm{
	{"Ruang kerja", "Space (Space divisi, Space bersama)", []string{"Pindah ruang", "Ruang divisi", "ruang bersama"}},
	{"Tugas saya lintas Space", "Jobdesk saya", []string{"Semua tugasku"}},
	{"Batas waktu", "tenggat", []string{"Deadline desain", "deadline desain"}},
	{"Penanggung jawab", "PJ (penanggung jawab)", []string{"PIC "}},
	{"Catatan rapat", "notulen", []string{"notulensi", "Notulensi"}},
	{"Halaman catatan", "Catatan", []string{"di Notes"}},
	{"Butir tindak lanjut", "tindak lanjut", []string{"action item"}},
	{"Pengingat pribadi", "Pengingat", []string{"Reminder pribadi", "Reminder baru"}},
	{"Colek anggota", "Ping: colek anggota di Space dan (opsional) WhatsApp", []string{"Kirim pengingat ke anggota", "Ingatkan anggota divisi"}},
	{"Wakil kadiv", "Wakil kadiv (45) pertama kali, lalu 45", []string{"Wakil operasional"}},
	{"Maskot dan pulau notifikasi", "Ace, pulau Ace", []string{"Dynamic Island"}},
	{"Bot WhatsApp", "Bot WhatsApp, perintah bot", []string{"Command bot"}},
	{"Aksi notifikasi", "Buka, Tunda 15 menit, Tandai dibaca", []string{"15 menit lagi", "Sudah lihat"}},
	{"Koneksi", "Terhubung, Luring, Ada bentrok", []string{"Tersambung", "Offline ·"}},
	{"Broadcast Humas", "Broadcast masuk", []string{"Inbox broadcast"}},
}

type glossaryTerm struct {
	concept, use string
	avoid        []string
}
