//go:build !windows && !js

package main

func islandSupported() bool                                            { return false }
func islandEnvironmentAllowed() bool                                   { return false }
func islandPrepareWindow(uintptr)                                      {}
func islandWindowScale(uintptr, int) float64                           { return 0 }
func islandSetRegion(uintptr, []islandRgnPiece)                        {}
func islandClearBackdrop(uintptr)                                      {}
func islandSpikeAcrylic(uintptr)                                       {}
func islandObstructed(uintptr) bool                                    { return false }
func islandDiagnose(uintptr) (string, string)                          { return "", "unsupported" }
func islandPosition(uintptr, uintptr, bool, int, int, float64) bool    { return false }
func islandPointer(uintptr, float64, float64) (float64, float64, bool) { return 0, 0, false }
func islandTravel(uintptr, bool, float64) float64                      { return 0 }
func islandCursorX() (float64, bool)                                   { return 0, false }
func islandMouseDown() bool                                            { return false }
