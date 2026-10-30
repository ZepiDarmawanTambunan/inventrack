package service

import (
	"time"

	"inventrack/backend/internal/models"
	"inventrack/backend/internal/repository"
	"inventrack/backend/internal/util"
)

// DashboardService menghitung agregat dashboard DARI DATA (tidak ada angka
// statis yang diketik tangan — pelajaran dari audit prototipe).
type DashboardService struct {
	Items *repository.ItemRepo
}

// Get menyusun ringkasan: total aset, nilai perolehan, nilai buku,
// akumulasi penyusutan, rincian per kategori/kondisi/status, daftar
// "perlu perhatian", dan stok habis pakai yang menipis/habis.
func (s *DashboardService) Get(companyID int64, scopeUnitID *int64) (*models.Dashboard, error) {
	items, err := s.Items.List(repository.ItemFilter{CompanyID: companyID, ScopeUnitID: scopeUnitID})
	if err != nil {
		return nil, err
	}
	locs, err := s.Items.ListLocations(companyID)
	if err != nil {
		return nil, err
	}
	stocks, err := s.Items.ListStocks(companyID)
	if err != nil {
		return nil, err
	}
	year := time.Now().Year()
	d := &models.Dashboard{
		ByCondition:    map[string]int{},
		ByStatus:       map[string]int{},
		ByCategory:     []models.CategoryAggregate{},
		AttentionItems: []models.Item{},
		LowStocks:      []models.ConsumableStock{},
	}
	catIdx := map[string]int{}
	for _, it := range items {
		// M3: barang "Dihapuskan" keluar dari hitungan aset aktif &
		// nilai buku dashboard (datanya tidak hilang — tetap tertelusur
		// di daftar inventaris, detail, dan log; hanya tidak lagi aset aktif).
		if it.Status == "Dihapuskan" {
			continue
		}
		d.TotalItems++
		d.TotalAcquisition += it.AcquisitionValue
		buku := util.NilaiBuku(it.AcquisitionValue, it.Category, it.AcquisitionYear, year)
		d.TotalBook += buku
		d.ByCondition[it.Condition]++
		d.ByStatus[it.Status]++
		idx, ok := catIdx[it.Category]
		if !ok {
			d.ByCategory = append(d.ByCategory, models.CategoryAggregate{Category: it.Category})
			idx = len(d.ByCategory) - 1
			catIdx[it.Category] = idx
		}
		d.ByCategory[idx].Count++
		d.ByCategory[idx].AcquisitionValue += it.AcquisitionValue
		d.ByCategory[idx].BookValue += buku
		// Perlu perhatian: kondisi bukan Baik, sedang diperbaiki, atau
		// masih menunggu pelabelan (belum siap dipakai resmi).
		if it.Condition != "Baik" || it.Status == "Perbaikan" || it.Status == "Menunggu Pelabelan" {
			cp := it
			cp.BookValue = buku
			d.AttentionItems = append(d.AttentionItems, cp)
		}
	}
	d.TotalDepreciation = d.TotalAcquisition - d.TotalBook
	d.AttentionCount = len(d.AttentionItems)
	// Lokasi yang terhitung hanya yang berada dalam cakupan pengguna.
	if scopeUnitID == nil {
		d.TotalLocations = len(locs)
	} else {
		for _, l := range locs {
			if l.UnitID == *scopeUnitID {
				d.TotalLocations++
			}
		}
	}
	for _, st := range stocks {
		if st.Qty < st.MinQty {
			d.LowStocks = append(d.LowStocks, st)
		}
	}
	return d, nil
}
