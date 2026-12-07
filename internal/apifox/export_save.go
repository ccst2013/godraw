package apifox

// SaveExport writes an exported OpenAPI document to a path the user chose in
// a native dialog. The choice stays with the caller (mygo.Dialog.Save), while
// the workspace protection and the 0600 atomic write stay here, where the
// legacy desktop build kept them.
func (s *Service) SaveExport(result ExportResult, choose func() (string, error)) (bool, error) {
	return saveExportSelection(result, s.store.Path(), choose)
}
