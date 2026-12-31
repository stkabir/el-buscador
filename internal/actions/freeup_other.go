//go:build !windows

package actions

import "context"

// Liberar espacio usa los archivos en la nube de Windows. En los demás sistemas se niega
// siempre, y la interfaz no lo muestra.

func CheckFreeUp(string, func(string) bool) error { return refuse(CodeNotSynced) }

func FreeUpSpace(context.Context, string) FreeUpResult { return FreeUpResult{Code: CodeNotSynced} }

func SurveyFreeUp(context.Context, string) FreeUpResult { return FreeUpResult{Code: CodeNotSynced} }
