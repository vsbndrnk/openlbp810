#pragma once
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    char text[1024];
} CaptMessage;

enum {
    CAPT_WAIT_READY = 2,
    CAPT_WAIT_MEDIA = 3,
    CAPT_WAIT_JAM = 4,
    CAPT_WAIT_COVER = 5,
    CAPT_WAIT_OFFLINE = 6,
    CAPT_WAIT_CARTRIDGE = 7,
};

int capt_devices(CaptMessage* result);
int capt_status(CaptMessage* result);
enum {
    CAPT_MONITOR_UNKNOWN, CAPT_MONITOR_READY, CAPT_MONITOR_PRINTING,
    CAPT_MONITOR_WAITING, CAPT_MONITOR_JAM, CAPT_MONITOR_NO_PAPER,
    CAPT_MONITOR_COVER, CAPT_MONITOR_NO_CARTRIDGE,
    CAPT_MONITOR_OFFLINE, CAPT_MONITOR_ERROR,
};
typedef struct {
    int state;
    int paper; // -1 when availability is unknown
    int document_active;
    uint32_t confirmed;
} CaptSnapshot;
void capt_refresh_snapshot(void);
CaptSnapshot capt_read_snapshot(void);
int capt_check_raster(const uint8_t* raster, size_t size, uint32_t width,
                      uint32_t height, size_t* compressed, CaptMessage* result);
int capt_print(const uint8_t* raster, size_t size, uint32_t width,
               uint32_t height, CaptMessage* result);
typedef struct CaptPrintSession CaptPrintSession;
int capt_begin_document(CaptPrintSession** session, CaptMessage* result);
int capt_send_page(CaptPrintSession* session, const uint8_t* raster, size_t size,
                   uint32_t width, uint32_t height, uint32_t* confirmed, CaptMessage* result);
int capt_finish_document(CaptPrintSession* session, uint32_t* confirmed, CaptMessage* result);
void capt_close_document(CaptPrintSession* session);

#ifdef __cplusplus
}
#endif
