package ant

import (
	"sync"

	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

type Scheduler struct {
	mu          sync.Mutex
	mainPattern []byte
	mainIndex   int
	txCount     uint64
	requested   []byte
	startup     []byte
}

func NewScheduler() *Scheduler {
	return &Scheduler{
		mainPattern: []byte{
			pageGeneralFEData,
			pageGeneralFEData,
			pageSpecificRowerData,
			pageGeneralSettings,
			pageGeneralFEData,
			pageGeneralFEData,
			pageSpecificRowerData,
			pageSpecificRowerData,
		},
		startup: []byte{
			pageManufacturerInfo,
			pageManufacturerInfo,
			pageProductInfo,
			pageProductInfo,
		},
	}
}

func (s *Scheduler) QueuePage(page byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !isSupportedPage(page) {
		return false
	}
	s.requested = append(s.requested, page)
	return true
}

func (s *Scheduler) Next(snapshot metrics.Snapshot, info DeviceInfo) [8]byte {
	s.mu.Lock()
	defer s.mu.Unlock()

	page := s.nextPageNumber()
	return EncodePage(page, snapshot, info)
}

func (s *Scheduler) nextPageNumber() byte {
	if len(s.requested) > 0 {
		page := s.requested[0]
		s.requested = s.requested[1:]
		return page
	}
	if len(s.startup) > 0 {
		page := s.startup[0]
		s.startup = s.startup[1:]
		return page
	}

	slot := s.txCount % 132
	s.txCount++

	switch slot {
	case 64, 65:
		return pageManufacturerInfo
	case 130, 131:
		return pageProductInfo
	default:
		page := s.mainPattern[s.mainIndex%len(s.mainPattern)]
		s.mainIndex++
		return page
	}
}

func isSupportedPage(page byte) bool {
	switch page {
	case pageGeneralFEData, pageGeneralSettings, pageSpecificRowerData, pageFECapabilities, pageCommandStatus, pageManufacturerInfo, pageProductInfo:
		return true
	default:
		return false
	}
}
