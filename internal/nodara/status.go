// Package nodara berisi fungsi murni Modul 11 (§12.10 dokumen rencana):
// mesin status node, geodesi, wilayah, suffix, dan kode tampil.
// Tanpa HTTP, database, dan router — semua keputusan warna normatif ada di sini.
package nodara

// Counts hitungan pelanggan eligible satu node.
type Counts struct {
	Eligible int
	Online   int
	Offline  int
}

// NodeInput masukan mesin status untuk 1 node.
type NodeInput struct {
	Counts
	BurstOffline int  // pelanggan yang putus dalam jendela burst terakhir
	HeldSeconds  int  // lama pola merah bertahan
	HasData      bool // pernah ada polling sukses untuk router ini
}

// StatusConfig ambang warna merah, dipetakan dari env (§12.10).
type StatusConfig struct {
	RedMinCustomers   int // NODARA_RED_MIN_CUSTOMERS
	RedOfflinePercent int // NODARA_RED_OFFLINE_PERCENT
	RedBurstSeconds   int // NODARA_RED_BURST_SECONDS (panjang jendela burst di sisi pemanggil)
	RedHoldSeconds    int // NODARA_RED_HOLD_SECONDS
}

// ConfigDefaults nilai default env normatif §12.10: 3, 75, 60, 30.
func ConfigDefaults() StatusConfig {
	return StatusConfig{
		RedMinCustomers:   3,
		RedOfflinePercent: 75,
		RedBurstSeconds:   60,
		RedHoldSeconds:    30,
	}
}

// NodeStatus mengevaluasi warna node dengan urutan normatif §12.10:
// abu → hijau → merah → kuning_tua → kuning.
func NodeStatus(in NodeInput, cfg StatusConfig) string {
	// Belum ada polling sukses, atau tidak ada pelanggan eligible.
	if !in.HasData || in.Eligible <= 0 {
		return "abu"
	}
	// Tidak ada yang offline berarti hijau.
	if in.Offline <= 0 {
		return "hijau"
	}
	// Merah: minimum pelanggan, minimal persentase eligible, burst offline
	// dalam jendela RedBurstSeconds minimal sama dengan offline yang dihitung,
	// dan pola bertahan minimal RedHoldSeconds.
	if in.Offline >= cfg.RedMinCustomers &&
		in.Offline*100 >= cfg.RedOfflinePercent*in.Eligible &&
		in.BurstOffline >= in.Offline &&
		in.HeldSeconds >= cfg.RedHoldSeconds {
		return "merah"
	}
	// Kuning tua: minimal 50 persen eligible, tetapi syarat merah belum lengkap.
	if in.Offline*100 >= 50*in.Eligible {
		return "kuning_tua"
	}
	// Ada offline di bawah 50 persen eligible.
	return "kuning"
}

// ParentStatus mengagregasi status induk (PON/ODC/OLT) dari SELURUH pelanggan
// eligible di bawahnya, bukan rata-rata warna anak (§12.10): jumlah
// eligible/online/offline, HasData jika minimal satu punya data, HeldSeconds
// diambil maksimum, dan BurstOffline dijumlahkan — putus serentak di beberapa
// anak tetap satu gelombang dalam jendela burst yang sama, sehingga ODC dengan
// 20 eligible 16 offline serentak menjadi merah (Lampiran B.3 "induk agregat").
// Aturan warna sama seperti node daun.
func ParentStatus(inputs []NodeInput, cfg StatusConfig) (string, Counts) {
	var total Counts
	hasData := false
	maxHeld, totalBurst := 0, 0
	for _, in := range inputs {
		total.Eligible += in.Eligible
		total.Online += in.Online
		total.Offline += in.Offline
		if in.HasData {
			hasData = true
		}
		if in.HeldSeconds > maxHeld {
			maxHeld = in.HeldSeconds
		}
		totalBurst += in.BurstOffline
	}
	status := NodeStatus(NodeInput{
		Counts:       total,
		BurstOffline: totalBurst,
		HeldSeconds:  maxHeld,
		HasData:      hasData,
	}, cfg)
	return status, total
}
