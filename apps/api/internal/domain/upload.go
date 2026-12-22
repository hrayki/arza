package domain

import (
	"time"

	"github.com/google/uuid"
)

type Upload struct {
	ID          uuid.UUID
	Name        string
	Mime        string
	Size        int64
	ChunkSize   int
	FolderID    *uuid.UUID
	Key         string
	StoreUpload string
	Parts       map[int]string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	FileID      *uuid.UUID
}

func (u *Upload) PartCount() int {
	return int((u.Size + int64(u.ChunkSize) - 1) / int64(u.ChunkSize))
}

func (u *Upload) PartSize(n int) int64 {
	return min(int64(u.ChunkSize), u.Size-int64(n-1)*int64(u.ChunkSize))
}
