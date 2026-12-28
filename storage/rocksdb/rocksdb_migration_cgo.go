//go:build cgo

package rocksdb

/*
#cgo CFLAGS: -I./connector
#include "migrate.h"
#include <stdlib.h>
*/
import "C"
import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

const migrationCopyChunkRecords uint64 = 5000

var testMigrationHook func(step string) error

func runLegacyMigrations(path string, rocks *RocksDBOptions) error {
	if rocks == nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(path, "CURRENT")); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("migration: stat %s: %w", path, err)
	}
	var arena *Arena
	var err error
	if arena, err = newArena(0, 0); err != nil {
		return fmt.Errorf("migration arena: %w", err)
	}
	defer arena.destroy()
	if len(rocks.LegacyColumnFamilies) == 0 {
		return checkManifestNames(path, rocks, arena)
	}
	var targets = make(map[string]*ColumnFamilyOptions, len(rocks.ColumnFamilies))
	for i := range rocks.ColumnFamilies {
		targets[rocks.ColumnFamilies[i].Name] = &rocks.ColumnFamilies[i]
	}
	var legacies = make(map[string]*LegacyColumnFamilyOptions, len(rocks.LegacyColumnFamilies))
	for i := range rocks.LegacyColumnFamilies {
		var lp = &rocks.LegacyColumnFamilies[i]
		var tp = targets[lp.TargetName]
		if tp != nil && lp.Name == lp.TargetName &&
			lp.ComparatorType == tp.ComparatorType && lp.MergeFactory == tp.MergeFactory {
			continue
		}
		legacies[rocks.LegacyColumnFamilies[i].Name] = lp
	}
	for _, lp := range legacies {
		if err := migrate(path, rocks, arena, lp, targets, legacies); err != nil {
			return fmt.Errorf("legacy cf %q: %w", lp.Name, err)
		}
	}
	return nil
}

func checkManifestNames(path string, rocks *RocksDBOptions, arena *Arena) error {
	var names []string
	var err error
	if names, err = listManifestCFNames(path, rocks, arena); err != nil {
		return fmt.Errorf("check manifest names: %w", err)
	}
	var namesMap = make(map[string]struct{}, len(rocks.ColumnFamilies))
	for i := range rocks.ColumnFamilies {
		namesMap[rocks.ColumnFamilies[i].Name] = struct{}{}
	}
	for _, n := range names {
		if n == "default" {
			continue
		}
		if strings.HasPrefix(n, migrationCFNamePrefix) {
			return fmt.Errorf("leftover migration intermediate CF %q: "+
				"it may hold the only copy of the data, re-add its "+
				"LegacyColumnFamilies entry to finish the migration", n)
		}
		if _, ok := namesMap[n]; !ok {
			return fmt.Errorf("manifest contains unknown column family %q: "+
				"add it to ColumnFamilies or to LegacyColumnFamilies", n)
		}
	}
	return nil
}

func listManifestCFNames(path string, rocks *RocksDBOptions, arena *Arena) ([]string, error) {
	var cErr CError
	var names **C.char
	var cpath = C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var count = C.mig_list_cf_names(cpath, rocks.toC(arena), &names, &cErr.p)
	if err := cErr.Error(); err != nil {
		return nil, fmt.Errorf("list column families: %w", err)
	}
	var items = unsafe.Slice(names, int(count))
	var result = make([]string, 0, len(items))
	for _, n := range items {
		result = append(result, C.GoString(n))
	}
	C.mig_free_cf_names(names, count)
	return result, nil
}

func migrate(path string, rocks *RocksDBOptions, arena *Arena, lp *LegacyColumnFamilyOptions, targets map[string]*ColumnFamilyOptions, legacies map[string]*LegacyColumnFamilyOptions) error {
	var names []string
	var err error
	if names, err = listManifestCFNames(path, rocks, arena); err != nil {
		return fmt.Errorf("list cf names: %w", err)
	}
	var descs []migDescriptor
	if descs, err = getDescs(names, targets, legacies); err != nil {
		return fmt.Errorf("get descriptors: %w", err)
	}
	var st manifestCFState = classifyCF(lp, descs)
	if st.ambiguous(lp) {
		if err = st.resolveAmbiguous(path, rocks, arena, lp, targets); err != nil {
			return err
		}
	}
	var ranPhaseA = st.legacy
	var copied uint64
	if st.legacy {
		var h *migHandle
		var err error
		if h, err = openMig(path, rocks, arena, st.descs); err != nil {
			return fmt.Errorf("open migration db: %w", err)
		}
		if copied, err = h.runPhaseA(lp, st.mid, targets); err != nil {
			h.close()
			return fmt.Errorf("phase A: %w", err)
		}
		h.close()
		if names, err = listManifestCFNames(path, rocks, arena); err != nil {
			return fmt.Errorf("list cf names: %w", err)
		}
		if descs, err = getDescs(names, targets, legacies); err != nil {
			return fmt.Errorf("get descriptors: %w", err)
		}
		st = classifyCF(lp, descs)
		if st.ambiguous(lp) {
			if err = st.resolveAmbiguous(path, rocks, arena, lp, targets); err != nil {
				return err
			}
		}
	}
	if !st.mid {
		return nil
	}
	var h *migHandle
	if h, err = openMig(path, rocks, arena, st.descs); err != nil {
		return fmt.Errorf("open migration db: %w", err)
	}
	defer h.close()
	var recopied uint64
	if recopied, err = h.runPhaseB(lp, st.target, targets); err != nil {
		return fmt.Errorf("phase B: %w", err)
	}
	if ranPhaseA && recopied != copied {
		return fmt.Errorf("copy count mismatch: %d copied to the intermediate, %d to the target", copied, recopied)
	}
	delete(legacies, lp.Name)
	return nil
}

type migDescriptor struct {
	name   string
	target *ColumnFamilyOptions
	legacy *LegacyColumnFamilyOptions
}

func (d *migDescriptor) toC(arena *Arena) *C.cf_opts_t {
	if d.target != nil {
		return d.target.toC(arena)
	}
	var cf = ColumnFamilyOptions{
		Name:           d.name,
		ComparatorType: d.legacy.ComparatorType,
		MergeFactory:   d.legacy.MergeFactory,
	}.WithDefaults()
	return cf.toC(arena)
}

func getDescs(manifestNames []string, targets map[string]*ColumnFamilyOptions, legacies map[string]*LegacyColumnFamilyOptions) ([]migDescriptor, error) {
	var descs = make([]migDescriptor, 0, len(manifestNames))
	for _, n := range manifestNames {
		if n == "default" {
			continue
		}
		if lp, ok := legacies[n]; ok {
			descs = append(descs, migDescriptor{name: n, legacy: lp})
			continue
		}
		if tp, ok := targets[n]; ok {
			descs = append(descs, migDescriptor{name: n, target: tp})
			continue
		}
		if strings.HasPrefix(n, migrationCFNamePrefix) {
			var suffix = n[len(migrationCFNamePrefix):]
			var owned bool
			for _, lp := range legacies {
				if lp.TargetName == suffix {
					owned = true
					break
				}
			}
			if !owned {
				return []migDescriptor{}, fmt.Errorf("leftover migration intermediate CF %q: "+
					"it may hold the only copy of the data, re-add its "+
					"LegacyColumnFamilies entry to finish the migration", n)
			}
			descs = append(descs, migDescriptor{name: n, target: targets[suffix]})
			continue
		}
		return []migDescriptor{}, fmt.Errorf("manifest contains unknown column family %q: "+
			"add it to ColumnFamilies or to LegacyColumnFamilies", n)
	}
	return descs, nil
}

func classifyCF(lp *LegacyColumnFamilyOptions, descs []migDescriptor) manifestCFState {
	var st = manifestCFState{
		descs: descs,
	}
	for _, desc := range descs {
		switch desc.name {
		case "default":
		case lp.Name:
			st.legacy = true
			if lp.Name == lp.TargetName {
				st.target = true
			}
		case lp.TargetName:
			st.target = true
		case migrationCFNamePrefix + lp.TargetName:
			st.mid = true
		}
	}
	return st
}

func testMigrationStep(step string) error {
	if testMigrationHook == nil {
		return nil
	}
	return testMigrationHook(step)
}

func openMig(path string, rocks *RocksDBOptions, arena *Arena, descs []migDescriptor) (*migHandle, error) {
	var names = (**C.char)(arena.alloc(
		uintptr(len(descs))*unsafe.Sizeof((*C.char)(nil)),
		unsafe.Alignof((*C.char)(nil)),
	))
	var cfOpts = (**C.cf_opts_t)(arena.alloc(
		uintptr(len(descs))*unsafe.Sizeof((*C.cf_opts_t)(nil)),
		unsafe.Alignof((*C.cf_opts_t)(nil)),
	))
	var nameItems = unsafe.Slice(names, len(descs))
	var optItems = unsafe.Slice(cfOpts, len(descs))
	for i := range descs {
		nameItems[i] = arena.cString(descs[i].name)
		optItems[i] = descs[i].toC(arena)
	}
	var cErr CError
	var cpath = C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var p = C.mig_open(cpath, rocks.toC(arena), names, cfOpts, C.size_t(len(descs)), &cErr.p)
	if err := cErr.Error(); err != nil {
		return nil, err
	}
	var index = make(map[string]uint8, len(descs)+1)
	for i := range descs {
		index[descs[i].name] = uint8(i + 1)
	}
	return &migHandle{p: p, arena: arena, index: index}, nil
}

type manifestCFState struct {
	legacy bool
	mid    bool
	target bool
	descs  []migDescriptor
}

func (st *manifestCFState) ambiguous(l *LegacyColumnFamilyOptions) bool {
	return l.Name == l.TargetName && st.legacy && st.target
}

func (st *manifestCFState) resolveAmbiguous(path string, rocks *RocksDBOptions, arena *Arena, l *LegacyColumnFamilyOptions, targets map[string]*ColumnFamilyOptions) error {
	var probe *migHandle
	var err error
	if probe, err = openMig(path, rocks, arena, st.descs); err == nil {
		probe.close()
		st.target = false
		return nil
	}
	var targetDescs = make([]migDescriptor, len(st.descs))
	copy(targetDescs, st.descs)
	for i := range targetDescs {
		if targetDescs[i].name == l.Name {
			targetDescs[i] = migDescriptor{name: l.Name, target: targets[l.TargetName]}
		}
	}
	var final *migHandle
	if final, err = openMig(path, rocks, arena, targetDescs); err != nil {
		return fmt.Errorf("cf %q opens neither with legacy nor with "+
			"target options: %w", l.Name, err)
	}
	final.close()
	st.legacy = false
	st.target = true
	st.descs = targetDescs
	return nil
}

type migHandle struct {
	p     *C.mig_t
	arena *Arena
	index map[string]uint8 // cf name -> handle index in mig_t
}

func (h *migHandle) runPhaseA(l *LegacyColumnFamilyOptions, dropPartialMid bool, targets map[string]*ColumnFamilyOptions) (uint64, error) {
	var midName = migrationCFNamePrefix + l.TargetName
	if dropPartialMid {
		if err := h.dropCF(midName); err != nil {
			return 0, fmt.Errorf("drop partial intermediate: %w", err)
		}
	}
	var midOpts = *targets[l.TargetName]
	midOpts.Name = midName
	if _, err := h.createCF(midOpts); err != nil {
		return 0, fmt.Errorf("create intermediate cf: %w", err)
	}
	if err := testMigrationStep("after_mid_created"); err != nil {
		return 0, fmt.Errorf("step after_mid_created: %w", err)
	}
	var copied uint64
	var err error
	if copied, err = h.copyCF(l.Name, midName); err != nil {
		return 0, fmt.Errorf("copy old to intermediate: %w", err)
	}
	if err = testMigrationStep("mid_copy_done"); err != nil {
		return 0, fmt.Errorf("step mid_copy_done: %w", err)
	}
	if err = h.flushWAL(); err != nil {
		return 0, fmt.Errorf("flush wal: %w", err)
	}
	if err := h.flushCF(midName); err != nil {
		return 0, fmt.Errorf("flush cf: %w", err)
	}
	if err := h.dropCF(l.Name); err != nil {
		return 0, fmt.Errorf("drop old cf: %w", err)
	}
	if err = testMigrationStep("old_dropped"); err != nil {
		return 0, fmt.Errorf("step old_dropped: %w", err)
	}
	return copied, nil
}

func (h *migHandle) runPhaseB(l *LegacyColumnFamilyOptions, dropTarget bool, targets map[string]*ColumnFamilyOptions) (uint64, error) {
	var midName = migrationCFNamePrefix + l.TargetName
	if dropTarget {
		if err := h.dropCF(l.TargetName); err != nil {
			return 0, fmt.Errorf("drop partial target: %w", err)
		}
	}
	if _, err := h.createCF(*targets[l.TargetName]); err != nil {
		return 0, fmt.Errorf("create target cf: %w", err)
	}
	if err := testMigrationStep("target_created"); err != nil {
		return 0, fmt.Errorf("step target_created: %w", err)
	}
	var recopied uint64
	var err error
	if recopied, err = h.copyCF(midName, l.TargetName); err != nil {
		return 0, fmt.Errorf("copy intermediate to target: %w", err)
	}
	if err = testMigrationStep("target_copy_done"); err != nil {
		return 0, fmt.Errorf("step target_copy_done: %w", err)
	}
	if err = h.flushWAL(); err != nil {
		return 0, fmt.Errorf("flush wal: %w", err)
	}
	if err := h.flushCF(l.TargetName); err != nil {
		return 0, fmt.Errorf("flush cf: %w", err)
	}
	if err = h.dropCF(midName); err != nil {
		return 0, fmt.Errorf("drop intermediate: %w", err)
	}
	return recopied, nil
}

func (h *migHandle) createCF(cf ColumnFamilyOptions) (uint8, error) {
	var cErr CError
	var cName = h.arena.cString(cf.Name)
	var idx = C.mig_create_cf(h.p, cName, cf.toC(h.arena), &cErr.p)
	if err := cErr.Error(); err != nil {
		return 0, fmt.Errorf("create cf %q: %w", cf.Name, err)
	}
	h.index[cf.Name] = uint8(idx)
	return uint8(idx), nil
}

func (h *migHandle) dropCF(name string) error {
	var idx uint8
	var ok bool
	if idx, ok = h.index[name]; !ok {
		return fmt.Errorf("drop cf %q: not open", name)
	}
	var cErr CError
	C.mig_drop_cf(h.p, C.uint8_t(idx), &cErr.p)
	if err := cErr.Error(); err != nil {
		return fmt.Errorf("drop cf %q: %w", name, err)
	}
	delete(h.index, name)
	for n, i := range h.index {
		if i > idx {
			h.index[n] = i - 1
		}
	}
	return nil
}

func (h *migHandle) copyCF(src, dst string) (uint64, error) {
	var total uint64
	var lastKey []byte
	for {
		var cLast *C.char
		var cLastLen C.size_t
		if lastKey != nil {
			cLast = (*C.char)(unsafe.Pointer(&lastKey[0]))
			cLastLen = C.size_t(len(lastKey))
		}
		var cErr CError
		var outKey *C.char
		var outLen C.size_t
		var n = C.mig_copy_chunk(h.p, C.uint8_t(h.index[src]), C.uint8_t(h.index[dst]),
			cLast, cLastLen, C.uint64_t(migrationCopyChunkRecords),
			&outKey, &outLen, &cErr.p)
		if err := cErr.Error(); err != nil {
			if outKey != nil {
				C.free(unsafe.Pointer(outKey))
			}
			return total, fmt.Errorf("copy cf %q -> cf %q: %w", src, dst, err)
		}
		if n == 0 {
			break
		}
		total += uint64(n)
		if outKey == nil {
			break
		}
		lastKey = C.GoBytes(unsafe.Pointer(outKey), C.int(outLen))
		C.free(unsafe.Pointer(outKey))
	}
	return total, nil
}

func (h *migHandle) flushWAL() error {
	var cErr CError
	C.mig_flush_wal(h.p, &cErr.p)
	if err := cErr.Error(); err != nil {
		return fmt.Errorf("flush wal: %w", err)
	}
	return nil
}

func (h *migHandle) flushCF(cf string) error {
	var idx uint8
	var ok bool
	if idx, ok = h.index[cf]; !ok {
		return fmt.Errorf("flush cf %q: not open", cf)
	}
	var cErr CError
	C.mig_flush_cf(h.p, C.uint8_t(idx), &cErr.p)
	if err := cErr.Error(); err != nil {
		return fmt.Errorf("flush cf %q: %w", cf, err)
	}
	return nil
}

func (h *migHandle) close() {
	C.mig_close(h.p)
	h.p = nil
}
