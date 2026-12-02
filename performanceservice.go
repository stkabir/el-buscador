package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"el-buscador/internal/disk"
	"el-buscador/internal/perf"
	"el-buscador/internal/rules"
)

// Niveles de consejo en orden: cada sugerencia arranca en su rango y la lista se
// lee de arriba a abajo sin encabezados.
const (
	perfLowFreePercent = 15 // menos de esto libre
	perfDevMinimum     = 500 << 20
	perfBinMinimum     = 1024 << 20
	perfDupMinimum     = 1024 << 20
	perfHiberMinimum   = 2 << 30
	perfShadowMinimum  = 3 << 30
	perfIndexMinimum   = 1024 << 20
)

// PerfSuggestion es una fila de la pestaña. Level trae el semáforo (seguro,
// revisar o no tocar), State dice si el ajuste está disponible, aplicado o es
// solo texto, y Action manda a una vista de la app: "dev", "dups", "explore",
// "bin" o "none".
type PerfSuggestion struct {
	ID         string      `json:"id"`
	Level      rules.Level `json:"level"`
	State      string      `json:"state"`
	CanRevert  bool        `json:"canRevert"`
	NeedsAdmin bool        `json:"needsAdmin"`
	Title      rules.Text  `json:"title"`
	Detail     rules.Text  `json:"detail"`
	Size       int64       `json:"size"`
	Action     string      `json:"action"`
	Path       string      `json:"path"`
}

// PerformanceReport junta las sugerencias y la lista de apps de inicio.
type PerformanceReport struct {
	Suggestions []PerfSuggestion    `json:"suggestions"`
	Startups    []perf.StartupEntry `json:"startups"`
	Free        int64               `json:"free"`
	Total       int64               `json:"total"`
}

// PerformanceService arma consejos de rendimiento con lo que la app ya sabe del
// último escaneo, y aplica o revierte los ajustes que la lista incluye.
type PerformanceService struct {
	scan    *ScanService
	dups    *DuplicateService
	system  perf.System
	undo    *perf.Undo
}

func newPerformanceService(scan *ScanService, dups *DuplicateService) *PerformanceService {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "el-buscador")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		dir = os.TempDir()
	}
	return &PerformanceService{
		scan: scan, dups: dups,
		system: perf.NewSystem(),
		undo:   perf.OpenUndo(filepath.Join(dir, "perf-undo.json")),
	}
}

// Recommendations calcula las sugerencias: el orden va de lo básico a lo
// avanzado, y cada una trae su semáforo.
func (s *PerformanceService) Recommendations() (PerformanceReport, error) {
	summary, err := s.scan.Summary()
	if err != nil {
		return PerformanceReport{}, err
	}
	root := summary.Root
	drive := s.scan.scannedDrive()

	report := PerformanceReport{Suggestions: []PerfSuggestion{}, Startups: []perf.StartupEntry{}}
	if usage, uerr := disk.Of(drive); uerr == nil {
		report.Free, report.Total = int64(usage.Free), int64(usage.Total)
	} else {
		// Un escaneo de prueba apunta a una carpeta, no a un disco.
		if system, serr := disk.System(); serr == nil {
			report.Free, report.Total = int64(system.Free), int64(system.Total)
		}
	}

	// Espacio: las alertas de siempre, con semáforo seguro.
	if report.Free > 0 && report.Total > 0 {
		usedPercent := 100 - report.Free*100/report.Total
		if usedPercent >= 100-perfLowFreePercent {
			report.Suggestions = append(report.Suggestions, PerfSuggestion{
				ID: "space-low", Level: rules.LevelSafe, State: perf.StateInfo,
				Title: rules.Text{
					ES: fmt.Sprintf("Tu disco va %d%% lleno", usedPercent),
					EN: fmt.Sprintf("Your disk is %d%% full", usedPercent),
				},
				Detail: rules.Text{
					ES: "Con poco espacio libre Windows se vuelve lento. Empieza por lo que la app ya marcó como seguro.",
					EN: "With little free space, Windows gets slow. Start with what the app already marked as safe.",
				},
			})
		}
	}
	if size := summary.Dev.SafeSize; size >= perfDevMinimum {
		report.Suggestions = append(report.Suggestions, PerfSuggestion{
			ID: "dev-safe", Level: rules.LevelSafe, State: perf.StateInfo,
			Title: rules.Text{
				ES: fmt.Sprintf("Puedes recuperar %s de basura dev", humanSize(size)),
				EN: fmt.Sprintf("You can recover %s of dev junk", humanSize(size)),
			},
			Detail: rules.Text{
				ES: "Son cachés de herramientas que se vuelven a crear solas. Limpiarlas libera espacio sin perder nada.",
				EN: "These are tool caches that rebuild themselves. Cleaning them frees space without losing anything.",
			},
			Size: size, Action: "dev",
		})
	}
	switch {
	case !s.dups.hasSearched():
		report.Suggestions = append(report.Suggestions, PerfSuggestion{
			ID: "dups", Level: rules.LevelSafe, State: perf.StateInfo,
			Title: rules.Text{
				ES: "Aún no buscas archivos repetidos",
				EN: "You haven't looked for repeated files yet",
			},
			Detail: rules.Text{
				ES: "Una búsqueda de unos minutos encuentra GB repetidos, sobre todo de fotos, videos y respaldos.",
				EN: "A search of a few minutes finds repeated GB, mostly photos, videos and backups.",
			},
			Action: "dups",
		})
	case s.dups.Report().Reclaimable >= perfDupMinimum:
		size := s.dups.Report().Reclaimable
		report.Suggestions = append(report.Suggestions, PerfSuggestion{
			ID: "dups", Level: rules.LevelSafe, State: perf.StateInfo,
			Title: rules.Text{
				ES: fmt.Sprintf("%s en archivos repetidos", humanSize(size)),
				EN: fmt.Sprintf("%s in repeated files", humanSize(size)),
			},
			Detail: rules.Text{
				ES: "Copias idénticas comprobadas con un hash. Puedes mandar los sobrantes a la papelera y conservar una de cada grupo.",
				EN: "Identical copies verified with a hash. You can send the extras to the Recycle Bin and keep one per group.",
			},
			Size: size, Action: "dups",
		})
	}
	if space := binSpaceOf(drive); space.Known && space.Used >= perfBinMinimum {
		report.Suggestions = append(report.Suggestions, PerfSuggestion{
			ID: "bin-full", Level: rules.LevelSafe, State: perf.StateInfo,
			Title: rules.Text{
				ES: fmt.Sprintf("Tu papelera tiene %s", humanSize(space.Used)),
				EN: fmt.Sprintf("Your Recycle Bin has %s", humanSize(space.Used)),
			},
			Detail: rules.Text{
				ES: "Ese espacio no se libera hasta que la vacías. Ábrela y recupera lo que quieras antes de vaciarla.",
				EN: "That space stays used until you empty it. Open it and restore what you want before emptying.",
			},
			Size: space.Used, Action: "bin",
		})
	}

	// Ajustes reales de Windows: cada uno con su estado y su semáforo.
	toggle := func(id string, level rules.Level, on bool, title, detail rules.Text, applied bool, canRevert, needsAdmin bool) {
		state := perf.StateAvailable
		if applied {
			state = perf.StateApplied
		}
		report.Suggestions = append(report.Suggestions, PerfSuggestion{
			ID: id, Level: level, State: state, CanRevert: canRevert, NeedsAdmin: needsAdmin,
			Title: title, Detail: detail,
		})
	}

	toggle(perf.IDTransparency, rules.LevelSafe, s.system.TransparencyOn(),
		rules.Text{
			ES: "Desactivar la transparencia",
			EN: "Turn off transparency",
		},
		rules.Text{
			ES: "Cada ventana con transparencia gasta trabajo al sistema. Sin ella, todo responde un poco más rápido y las ventanas se ven planas; se vuelve a activar cuando quieras.",
			EN: "Every see-through window costs the system work. Without it, everything responds a bit faster and windows look flat; you can turn it back on anytime.",
		},
		!s.system.TransparencyOn(), s.canRevert(perf.IDTransparency), false)

	toggle(perf.IDUIEffects, rules.LevelSafe, s.system.UIEffectsOn(),
		rules.Text{
			ES: "Desactivar las animaciones y efectos",
			EN: "Turn off animations and effects",
		},
		rules.Text{
			ES: "Las animaciones de ventanas y menús gastan tiempo en cada clic. Sin ellas todo aparece al instante; cambia el aspecto del sistema y se restaura fácil.",
			EN: "Window and menu animations spend time on every click. Without them everything appears instantly; it changes the look and it's easy to restore.",
		},
		!s.system.UIEffectsOn(), s.canRevert(perf.IDUIEffects), false)

	toggle(perf.IDMenuDelay, rules.LevelSafe, s.system.MenuDelayOn(),
		rules.Text{
			ES: "Menús que abren al instante",
			EN: "Menus that open instantly",
		},
		rules.Text{
			ES: "Windows espera 400 milisegundos antes de abrir cada menú. En cero, los menús aparecen de una; se nota sobre todo con el clic derecho.",
			EN: "Windows waits 400 milliseconds before opening each menu. At zero, menus appear right away; you notice it most with right-click.",
		},
		!s.system.MenuDelayOn(), s.canRevert(perf.IDMenuDelay), false)

	if startups, err := s.system.Startups(); err == nil {
		report.Startups = startups
		enabled := 0
		for _, entry := range startups {
			if entry.Enabled {
				enabled++
			}
		}
		if len(startups) > 0 {
			title := rules.Text{
				ES: fmt.Sprintf("%d programas habilitados arrancan con Windows", enabled),
				EN: fmt.Sprintf("%d programs enabled to start with Windows", enabled),
			}
			detail := rules.Text{
				ES: "Cada uno ocupa memoria y alarga el arranque. Da de baja los que no uses; se vuelven a habilitar aquí mismo.",
				EN: "Each one uses memory and slows startup. Turn off the ones you don't use; you can re-enable them right here.",
			}
			if enabled == 0 {
				title = rules.Text{
					ES: "Ya no arranca nada con Windows",
					EN: "Nothing starts with Windows anymore",
				}
				detail = rules.Text{
					ES: "Aquí puedes volver a habilitar lo que desactivaste, o dar de baja algo que se haya vuelto a activar.",
					EN: "Here you can re-enable what you turned off, or turn off something that got re-enabled.",
				}
			}
			report.Suggestions = append(report.Suggestions, PerfSuggestion{
				ID: "startup-apps", Level: rules.LevelReview, State: perf.StateInfo,
				Title: title, Detail: detail,
			})
		}
	}

	toggle(perf.IDGameDVR, rules.LevelReview, s.system.GameDVROn(),
		rules.Text{
			ES: "Desactivar la grabación en segundo plano",
			EN: "Turn off background recording",
		},
		rules.Text{
			ES: "Xbox Game Bar puede estar grabando lo que haces por si pulsas capturar. Sin grabar en segundo plano, los juegos y apps corren con más margen.",
			EN: "Xbox Game Bar may be recording what you do in case you hit capture. Without background recording, games and apps run with more headroom.",
		},
		!s.system.GameDVROn(), s.canRevert(perf.IDGameDVR), false)

	if hiberfil := s.scan.scannedSize(joinRoot(root, "hiberfil.sys")); hiberfil >= perfHiberMinimum || s.canRevert(perf.IDHibernation) {
		if s.system.Elevated() {
			toggle(perf.IDHibernation, rules.LevelReview, hiberfil > 0,
				rules.Text{
					ES: fmt.Sprintf("Apagar la hibernación y el arranque rápido (%s)", humanSize(hiberfil)),
					EN: fmt.Sprintf("Turn off hibernation and fast startup (%s)", humanSize(hiberfil)),
				},
				rules.Text{
					ES: "Libera el archivo de hibernación y apaga el arranque rápido. El equipo tardará un poco más en arrancar y no podrás hibernar. Se vuelve a activar aquí mismo.",
					EN: "It frees the hibernation file and turns off fast startup. The computer will take a bit longer to start and you won't be able to hibernate. You can turn it back on right here.",
				},
				hiberfil == 0, s.canRevert(perf.IDHibernation), false)
			if rec := &report.Suggestions[len(report.Suggestions)-1]; rec.ID == perf.IDHibernation {
				rec.Size = hiberfil
			}
		} else {
			report.Suggestions = append(report.Suggestions, PerfSuggestion{
				ID: perf.IDHibernation, Level: rules.LevelReview, State: perf.StateInfo, NeedsAdmin: true,
				Title: rules.Text{
					ES: fmt.Sprintf("La hibernación guarda %s en el disco", humanSize(hiberfil)),
					EN: fmt.Sprintf("Hibernation keeps %s on the disk", humanSize(hiberfil)),
				},
				Detail: rules.Text{
					ES: "Es el archivo que permite hibernar y el arranque rápido. Si nunca hibernas, el comando oficial powercfg /h off lo apaga y libera ese espacio. Si lo usas, no hagas nada.",
					EN: "It's the file behind hibernation and fast startup. If you never hibernate, the official command powercfg /h off turns it off and frees that space. If you use it, do nothing.",
				},
				Size: hiberfil,
			})
		}
	}

	if scheme, err := s.system.PowerScheme(); err == nil {
		applied := scheme == perf.SchemeHighPerformance()
		toggle(perf.IDPowerPlan, rules.LevelReview, !applied,
			rules.Text{
				ES: "Plan de energía de máximo rendimiento",
				EN: "Maximum-performance power plan",
			},
			rules.Text{
				ES: "Pone el procesador a trabajar sin recortes; gasta más batería en laptops. Tu plan actual queda guardado para devolverlo.",
				EN: "It lets the processor work without cuts; it drains the battery on laptops. Your current plan is kept to switch back.",
			},
			applied, s.canRevert(perf.IDPowerPlan), false)
	}

	if size := s.scan.scannedSize(joinRoot(root, "System Volume Information")); size >= perfShadowMinimum {
		report.Suggestions = append(report.Suggestions, PerfSuggestion{
			ID: "shadow-copies", Level: rules.LevelReview, State: perf.StateInfo, NeedsAdmin: true,
			Title: rules.Text{
				ES: fmt.Sprintf("Los puntos de restauración pesan %s", humanSize(size)),
				EN: fmt.Sprintf("Restore points take %s", humanSize(size)),
			},
			Detail: rules.Text{
				ES: fmt.Sprintf("Son copias para volver atrás si algo falla. Puedes limitar su espacio con el comando oficial vssadmin resize shadowstorage /for=%s /on=%s /maxsize=5%%: Windows borra los más viejos, así que quedan menos puntos a los que volver.", drive, drive),
				EN: fmt.Sprintf("They are copies to roll back to if something breaks. You can cap their space with the official command vssadmin resize shadowstorage /for=%s /on=%s /maxsize=5%%: Windows deletes the oldest ones, so fewer rollbacks remain.", drive, drive),
			},
			Size: size,
		})
	}
	if size := s.scan.scannedSize(joinRoot(root, `ProgramData\Microsoft\Search\Data\Applications\Windows\Windows.edb`)); size >= perfIndexMinimum {
		report.Suggestions = append(report.Suggestions, PerfSuggestion{
			ID: "search-index", Level: rules.LevelReview, State: perf.StateInfo,
			Title: rules.Text{
				ES: fmt.Sprintf("El índice de búsqueda de Windows pesa %s", humanSize(size)),
				EN: fmt.Sprintf("The Windows search index weighs %s", humanSize(size)),
			},
			Detail: rules.Text{
				ES: "Ayuda a encontrar archivos rápido, pero a veces crece de más. Se reconstruye solo en Configuración, Búsqueda de Windows: elige Reconstruir y en un rato vuelve a estar listo.",
				EN: "It helps find files fast, but sometimes it grows too much. It rebuilds itself in Settings, Windows Search: choose Rebuild and it's ready again in a while.",
			},
			Size: size,
		})
	}

	// Mitos: el semáforo rojo explica por qué no conviene tocarlos.
	report.Suggestions = append(report.Suggestions, PerfSuggestion{
		ID: "pagefile-off", Level: rules.LevelKeep, State: perf.StateInfo,
		Title: rules.Text{
			ES: "No apagues la memoria virtual",
			EN: "Don't turn off virtual memory",
		},
		Detail: rules.Text{
			ES: "El archivo de paginación es donde respira Windows cuando la RAM se llena. Apagarlo provoca fallos y no acelera nada.",
			EN: "The page file is where Windows breathes when RAM fills up. Turning it off causes crashes and doesn't speed anything up.",
		},
	})
	report.Suggestions = append(report.Suggestions, PerfSuggestion{
		ID: "ssd-defrag", Level: rules.LevelKeep, State: perf.StateInfo,
		Title: rules.Text{
			ES: "No desfragmentes el SSD a mano",
			EN: "Don't manually defragment your SSD",
		},
		Detail: rules.Text{
			ES: "Un SSD no se fragmenta como un disco mecánico, y Windows ya lo optimiza por su cuenta. Desfragmentarlo solo lo desgasta.",
			EN: "An SSD doesn't fragment like a mechanical disk, and Windows already optimizes it on its own. Defragmenting it just wears it out.",
		},
	})
	report.Suggestions = append(report.Suggestions, PerfSuggestion{
		ID: "ram-cleaners", Level: rules.LevelKeep, State: perf.StateInfo,
		Title: rules.Text{
			ES: "No uses limpiadores de RAM",
			EN: "Don't use RAM cleaners",
		},
		Detail: rules.Text{
			ES: "Vaciar la memoria a la fuerza obliga a Windows a releer todo del disco: el equipo va más lento, no más rápido.",
			EN: "Forcing memory empty makes Windows re-read everything from disk: the computer gets slower, not faster.",
		},
	})

	return report, nil
}

// canRevert dice si hay registro de cómo estaba un ajuste antes de tocarlo.
func (s *PerformanceService) canRevert(id string) bool {
	_, ok, err := s.undo.Before(id)
	return err == nil && ok
}

// Apply cambia un ajuste a su estado recomendado, tras anotar cómo estaba.
// La confirmación vive en la interfaz: aquí no se vuelve a preguntar.
func (s *PerformanceService) Apply(id string) error {
	before, err := s.system.Set(id, true)
	if err != nil {
		return err
	}
	return s.undo.Record(id, before)
}

// Revert devuelve un ajuste a cómo estaba antes de tocarlo.
func (s *PerformanceService) Revert(id string) error {
	before, ok, err := s.undo.Before(id)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no hay cambios que deshacer")
	}
	if err := s.system.Revert(id, before); err != nil {
		return err
	}
	return s.undo.Forget(id)
}

// Restore devuelve un ajuste al valor de Windows, cuando no hay diario que
// deshacer porque el cambio lo hizo el usuario por su cuenta.
func (s *PerformanceService) Restore(id string) error {
	_, err := s.system.Set(id, false)
	return err
}

// SetStartup habilita o da de baja un programa de inicio del usuario actual.
func (s *PerformanceService) SetStartup(name, scope, kind string, enabled bool) error {
	entry := perf.StartupEntry{Name: name, Scope: scope, Kind: kind}
	return s.system.SetStartup(entry, enabled)
}

// joinRoot une la raíz del escaneo con una ruta relativa, sin doble barra.
func joinRoot(root, relative string) string {
	if strings.HasSuffix(root, `\`) {
		return root + relative
	}
	return root + `\` + relative
}

// humanSize pinta tamaños para los consejos. Va sin formato de región porque los
// textos del consejo se arman en el servidor; el resto de la app formatea en la UI.
func humanSize(size int64) string {
	const (
		kib = 1 << 10
		mib = 1 << 20
		gib = 1 << 30
	)
	switch {
	case size >= gib:
		gb := float64(size) / gib
		if gb >= 10 {
			return fmt.Sprintf("%.0f GB", gb)
		}
		return fmt.Sprintf("%.1f GB", gb)
	case size >= mib:
		return fmt.Sprintf("%d MB", size/mib)
	default:
		return fmt.Sprintf("%d KB", size/kib)
	}
}
