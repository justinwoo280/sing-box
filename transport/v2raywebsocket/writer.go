package v2raywebsocket

import (
	"encoding/binary"
	"io"
	"math/rand"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/ws"
)

type Writer struct {
	writer        N.ExtendedWriter
	isServer      bool
	frontHeadroom int
	rearHeadroom  int
	scratchBuffer *buf.Buffer
}

const maxWriteBufferSize = 64 * 1024

func NewWriter(writer io.Writer, state ws.State) *Writer {
	extendedWriter := bufio.NewExtendedWriter(writer)
	return &Writer{
		writer:        extendedWriter,
		isServer:      state == ws.StateServerSide,
		frontHeadroom: N.CalculateFrontHeadroom(extendedWriter),
		rearHeadroom:  N.CalculateRearHeadroom(extendedWriter),
	}
}

func (w *Writer) Write(p []byte) (int, error) {
	headerLen := frameHeaderLen(len(p), w.isServer)
	bufferLen := w.frontHeadroom + headerLen + len(p) + w.rearHeadroom
	if bufferLen > maxWriteBufferSize {
		buffer := buf.As(make([]byte, bufferLen))
		buffer.Resize(w.frontHeadroom+headerLen, 0)
		buffer.Reserve(w.rearHeadroom)
		buffer.Truncate(copy(buffer.FreeBytes(), p))
		if err := w.writeFrame(buffer); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	if w.scratchBuffer == nil || w.scratchBuffer.RawCap() < bufferLen {
		w.scratchBuffer = buf.As(make([]byte, bufferLen))
	}
	buffer := w.scratchBuffer
	buffer.Reset()
	buffer.Resize(w.frontHeadroom+headerLen, 0)
	buffer.Reserve(w.rearHeadroom)
	buffer.Truncate(copy(buffer.FreeBytes(), p))
	err := w.writeFrame(buffer)
	buffer.Reset()
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *Writer) WriteBuffer(buffer *buf.Buffer) error {
	return w.writeFrame(buffer)
}

func (w *Writer) writeFrame(buffer *buf.Buffer) error {
	var payloadBitLength int
	dataLen := buffer.Len()
	data := buffer.Bytes()
	if dataLen < 126 {
		payloadBitLength = 1
	} else if dataLen < 65536 {
		payloadBitLength = 3
	} else {
		payloadBitLength = 9
	}

	var headerLen int
	headerLen += 1 // FIN / RSV / OPCODE
	headerLen += payloadBitLength
	if !w.isServer {
		headerLen += 4 // MASK KEY
	}

	header := buffer.ExtendHeader(headerLen)
	header[0] = byte(ws.OpBinary) | 0x80
	if w.isServer {
		header[1] = 0
	} else {
		header[1] = 1 << 7
	}

	if dataLen < 126 {
		header[1] |= byte(dataLen)
	} else if dataLen < 65536 {
		header[1] |= 126
		binary.BigEndian.PutUint16(header[2:], uint16(dataLen))
	} else {
		header[1] |= 127
		binary.BigEndian.PutUint64(header[2:], uint64(dataLen))
	}

	if !w.isServer {
		maskKey := rand.Uint32()
		binary.BigEndian.PutUint32(header[1+payloadBitLength:], maskKey)
		ws.Cipher(data, [4]byte(header[1+payloadBitLength:]), 0)
	}

	return wrapWsError(w.writer.WriteBuffer(buffer))
}

func frameHeaderLen(dataLen int, isServer bool) int {
	payloadBitLength := 1
	if dataLen >= 126 && dataLen < 65536 {
		payloadBitLength = 3
	} else if dataLen >= 65536 {
		payloadBitLength = 9
	}
	headerLen := 1 + payloadBitLength
	if !isServer {
		headerLen += 4
	}
	return headerLen
}

func (w *Writer) FrontHeadroom() int {
	return ws.MaxHeaderSize
}

var _ N.FrontHeadroom = (*Writer)(nil)
