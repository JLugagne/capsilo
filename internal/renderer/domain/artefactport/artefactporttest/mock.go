// Package artefactporttest provides function-based test doubles for renderer artefactport.
package artefactporttest

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
)

type MockArtefacts struct {
	GetPublicAccessFn func(ctx context.Context, artefactID string) (string, error)
	PublicGateFn      func(ctx context.Context, artefactID string) (artefactport.PublicGate, error)
	VerifyPasswordFn  func(ctx context.Context, artefactID, password string) (artefactport.PublicGate, error)
	RecordViewFn      func(ctx context.Context, artefactID string) error
	GetFileFn         func(ctx context.Context, artefactID, filePath string, versionNum int) (artefactport.File, error)
	GetPagesFn        func(ctx context.Context, artefactID string, versionNum int) ([]artefactport.Page, error)
	GetTitleFn        func(ctx context.Context, artefactID string, versionNum int) (string, error)
	DocDBStatsFn      func(ctx context.Context, artefactID string) (artefactport.DocDBStats, error)
	ListDocumentsFn   func(ctx context.Context, artefactID string, caller artefactport.Caller, collection string, opts artefactport.ListOptions) ([]artefactport.Document, error)
	QueryDocumentsFn  func(ctx context.Context, artefactID string, caller artefactport.Caller, collection string, spec artefactport.QuerySpec) (artefactport.QueryResult, error)
	GetDocumentFn     func(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string) (artefactport.Document, error)
	PutDocumentFn     func(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string, data json.RawMessage, expectedVersion *int) (artefactport.Document, error)
	DeleteDocumentFn  func(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string) error
	DocumentChangeFn  func(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error)
	LoadCRDTFn        func(ctx context.Context, artefactID, name string, since int64) (artefactport.CRDTState, error)
	AppendCRDTFn      func(ctx context.Context, artefactID string, caller artefactport.Caller, name string, update []byte) (artefactport.CRDTAppend, error)
	CompactCRDTFn     func(ctx context.Context, artefactID string, caller artefactport.Caller, name string, snapshot []byte, uptoSeq int64) error
	CRDTUpdateFn      func(ctx context.Context, artefactID, name string, seq int64) ([]byte, error)
	UploadFileFn      func(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, name string, data []byte) (artefactport.VisitorFile, error)
	ListFilesFn       func(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket string, opts artefactport.FileListOptions) (artefactport.FileList, error)
	GetFileMetaFn     func(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, fileID string) (artefactport.VisitorFile, error)
	DeleteFileFn      func(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, fileID string) error
	OpenFileFn        func(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string) (artefactport.VisitorFile, error)
	StatFileFn        func(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string) (artefactport.VisitorFile, error)
	OpenFileRangeFn   func(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string, start, length int64) (artefactport.VisitorFile, error)
}

func (m *MockArtefacts) UploadVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, name string, data []byte) (artefactport.VisitorFile, error) {
	if m.UploadFileFn == nil {
		panic("MockArtefacts.UploadFileFn not set")
	}
	return m.UploadFileFn(ctx, artefactID, caller, bucket, name, data)
}

func (m *MockArtefacts) ListVisitorFiles(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket string, opts artefactport.FileListOptions) (artefactport.FileList, error) {
	if m.ListFilesFn == nil {
		panic("MockArtefacts.ListFilesFn not set")
	}
	return m.ListFilesFn(ctx, artefactID, caller, bucket, opts)
}

func (m *MockArtefacts) GetVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, fileID string) (artefactport.VisitorFile, error) {
	if m.GetFileMetaFn == nil {
		panic("MockArtefacts.GetFileMetaFn not set")
	}
	return m.GetFileMetaFn(ctx, artefactID, caller, bucket, fileID)
}

func (m *MockArtefacts) DeleteVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, bucket, fileID string) error {
	if m.DeleteFileFn == nil {
		panic("MockArtefacts.DeleteFileFn not set")
	}
	return m.DeleteFileFn(ctx, artefactID, caller, bucket, fileID)
}

func (m *MockArtefacts) OpenVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string) (artefactport.VisitorFile, error) {
	if m.OpenFileFn == nil {
		panic("MockArtefacts.OpenFileFn not set")
	}
	return m.OpenFileFn(ctx, artefactID, caller, fileID)
}

func (m *MockArtefacts) StatVisitorFile(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string) (artefactport.VisitorFile, error) {
	if m.StatFileFn == nil {
		panic("MockArtefacts.StatFileFn not set")
	}
	return m.StatFileFn(ctx, artefactID, caller, fileID)
}

func (m *MockArtefacts) OpenVisitorFileRange(ctx context.Context, artefactID string, caller artefactport.FileCaller, fileID string, start, length int64) (artefactport.VisitorFile, error) {
	if m.OpenFileRangeFn == nil {
		panic("MockArtefacts.OpenFileRangeFn not set")
	}
	return m.OpenFileRangeFn(ctx, artefactID, caller, fileID, start, length)
}

func (m *MockArtefacts) LoadCRDT(ctx context.Context, artefactID, name string, since int64) (artefactport.CRDTState, error) {
	if m.LoadCRDTFn == nil {
		panic("MockArtefacts.LoadCRDTFn not set")
	}
	return m.LoadCRDTFn(ctx, artefactID, name, since)
}

func (m *MockArtefacts) AppendCRDT(ctx context.Context, artefactID string, caller artefactport.Caller, name string, update []byte) (artefactport.CRDTAppend, error) {
	if m.AppendCRDTFn == nil {
		panic("MockArtefacts.AppendCRDTFn not set")
	}
	return m.AppendCRDTFn(ctx, artefactID, caller, name, update)
}

func (m *MockArtefacts) CompactCRDT(ctx context.Context, artefactID string, caller artefactport.Caller, name string, snapshot []byte, uptoSeq int64) error {
	if m.CompactCRDTFn == nil {
		panic("MockArtefacts.CompactCRDTFn not set")
	}
	return m.CompactCRDTFn(ctx, artefactID, caller, name, snapshot, uptoSeq)
}

func (m *MockArtefacts) CRDTUpdate(ctx context.Context, artefactID, name string, seq int64) ([]byte, error) {
	if m.CRDTUpdateFn == nil {
		panic("MockArtefacts.CRDTUpdateFn not set")
	}
	return m.CRDTUpdateFn(ctx, artefactID, name, seq)
}

func (m *MockArtefacts) DocumentChange(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error) {
	if m.DocumentChangeFn == nil {
		panic("MockArtefacts.DocumentChangeFn not set")
	}
	return m.DocumentChangeFn(ctx, artefactID, collection, docID, withDocument)
}

var _ artefactport.Artefacts = (*MockArtefacts)(nil)

func (m *MockArtefacts) GetPublicAccess(ctx context.Context, artefactID string) (string, error) {
	if m.GetPublicAccessFn == nil {
		return "none", nil
	}
	return m.GetPublicAccessFn(ctx, artefactID)
}

func (m *MockArtefacts) PublicGate(ctx context.Context, artefactID string) (artefactport.PublicGate, error) {
	if m.PublicGateFn == nil {
		panic("MockArtefacts.PublicGateFn not set")
	}
	return m.PublicGateFn(ctx, artefactID)
}

func (m *MockArtefacts) VerifyPublicPassword(ctx context.Context, artefactID, password string) (artefactport.PublicGate, error) {
	if m.VerifyPasswordFn == nil {
		panic("MockArtefacts.VerifyPasswordFn not set")
	}
	return m.VerifyPasswordFn(ctx, artefactID, password)
}

func (m *MockArtefacts) RecordView(ctx context.Context, artefactID string) error {
	if m.RecordViewFn == nil {
		panic("MockArtefacts.RecordViewFn not set")
	}
	return m.RecordViewFn(ctx, artefactID)
}

func (m *MockArtefacts) GetFile(ctx context.Context, artefactID, filePath string, versionNum int) (artefactport.File, error) {
	if m.GetFileFn == nil {
		panic("MockArtefacts.GetFileFn not set")
	}
	return m.GetFileFn(ctx, artefactID, filePath, versionNum)
}

func (m *MockArtefacts) GetPages(ctx context.Context, artefactID string, versionNum int) ([]artefactport.Page, error) {
	if m.GetPagesFn == nil {
		panic("MockArtefacts.GetPagesFn not set")
	}
	return m.GetPagesFn(ctx, artefactID, versionNum)
}

func (m *MockArtefacts) GetTitle(ctx context.Context, artefactID string, versionNum int) (string, error) {
	if m.GetTitleFn == nil {
		return "", nil
	}
	return m.GetTitleFn(ctx, artefactID, versionNum)
}

func (m *MockArtefacts) DocDBStats(ctx context.Context, artefactID string) (artefactport.DocDBStats, error) {
	if m.DocDBStatsFn == nil {
		panic("MockArtefacts.DocDBStatsFn not set")
	}
	return m.DocDBStatsFn(ctx, artefactID)
}

func (m *MockArtefacts) ListDocuments(ctx context.Context, artefactID string, caller artefactport.Caller, collection string, opts artefactport.ListOptions) ([]artefactport.Document, error) {
	if m.ListDocumentsFn == nil {
		panic("MockArtefacts.ListDocumentsFn not set")
	}
	return m.ListDocumentsFn(ctx, artefactID, caller, collection, opts)
}

func (m *MockArtefacts) QueryDocuments(ctx context.Context, artefactID string, caller artefactport.Caller, collection string, spec artefactport.QuerySpec) (artefactport.QueryResult, error) {
	if m.QueryDocumentsFn == nil {
		panic("MockArtefacts.QueryDocumentsFn not set")
	}
	return m.QueryDocumentsFn(ctx, artefactID, caller, collection, spec)
}

func (m *MockArtefacts) GetDocument(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string) (artefactport.Document, error) {
	if m.GetDocumentFn == nil {
		panic("MockArtefacts.GetDocumentFn not set")
	}
	return m.GetDocumentFn(ctx, artefactID, caller, collection, docID)
}

func (m *MockArtefacts) PutDocument(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string, data json.RawMessage, expectedVersion *int) (artefactport.Document, error) {
	if m.PutDocumentFn == nil {
		panic("MockArtefacts.PutDocumentFn not set")
	}
	return m.PutDocumentFn(ctx, artefactID, caller, collection, docID, data, expectedVersion)
}

func (m *MockArtefacts) DeleteDocument(ctx context.Context, artefactID string, caller artefactport.Caller, collection, docID string) error {
	if m.DeleteDocumentFn == nil {
		panic("MockArtefacts.DeleteDocumentFn not set")
	}
	return m.DeleteDocumentFn(ctx, artefactID, caller, collection, docID)
}
