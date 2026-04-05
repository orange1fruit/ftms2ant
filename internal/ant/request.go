package ant

type PageRequest struct {
	Page          byte
	ResponseCount int
	AckRequested  bool
}

func ParsePageRequest(msg Message) (PageRequest, bool) {
	if msg.ID != msgAcknowledgedData && msg.ID != msgBroadcastData {
		return PageRequest{}, false
	}
	if len(msg.Data) < 9 {
		return PageRequest{}, false
	}
	if msg.Data[1] != pageRequestData {
		return PageRequest{}, false
	}
	if msg.Data[8] != 0x01 {
		return PageRequest{}, false
	}

	responseCount := int(msg.Data[6] & 0x7F)
	if responseCount == 0 {
		responseCount = 1
	}

	return PageRequest{
		Page:          msg.Data[7],
		ResponseCount: responseCount,
		AckRequested:  msg.Data[6]&0x80 != 0,
	}, true
}
