//go:build gio && !android

package main

/*
#include <stdlib.h>
#if defined(__GLIBC__)
#include <malloc.h>
#endif
static void release_unused_pages(void) {
#if defined(__GLIBC__)
    malloc_trim(0);
#endif
}
*/
import "C"

func init() { trimGraphicsHeap = func() { C.release_unused_pages() } }
