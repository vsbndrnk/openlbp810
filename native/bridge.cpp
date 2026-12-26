#include "bridge.h"
#include "usb.hpp"

#include "libcapt/BasicCaptPrinter.hpp"
#include "libcapt/Compression/Decoder/DecoderStreambuf.hpp"
#include "libcapt/Compression/ScoaStreambuf.hpp"
#include "libcapt/Protocol/ProtocolError.hpp"

#include <chrono>
#include <cstdio>
#include <iterator>
#include <memory>
#include <mutex>
#include <sstream>
#include <stdexcept>
#include <string>
#include <system_error>

namespace {
using namespace std::chrono_literals;
using Clock = std::chrono::steady_clock;

struct Deadline {
    Clock::time_point end = Clock::time_point::max();
    bool stop_requested() const { return Clock::now() >= end; }
};

struct PrinterWait : std::runtime_error {
    int code;
    PrinterWait(int code, const std::string& message) : std::runtime_error(message), code(code) {}
};

std::mutex snapshot_mutex;
CaptSnapshot snapshot{CAPT_MONITOR_UNKNOWN, -1, 0, 0};

int monitor_state(const Capt::ExtendedStatus& status) {
    if ((status.Engine & Capt::JAM) != 0) return CAPT_MONITOR_JAM;
    if ((status.Engine & Capt::DOOR_OPEN) != 0) return CAPT_MONITOR_COVER;
    if ((status.Engine & Capt::NO_CARTRIDGE) != 0) return CAPT_MONITOR_NO_CARTRIDGE;
    if ((status.Engine & Capt::NO_PRINT_PAPER) != 0) return CAPT_MONITOR_NO_PAPER;
    if (status.ServiceCall() || status.VideoDataError()) return CAPT_MONITOR_ERROR;
    if (status.IsPrinting()) return CAPT_MONITOR_PRINTING;
    return status.Ready() && !status.UnitReserved() ? CAPT_MONITOR_READY : CAPT_MONITOR_WAITING;
}

void observe_status(const Capt::ExtendedStatus& status) {
    std::lock_guard lock(snapshot_mutex);
    snapshot.state = monitor_state(status);
    snapshot.paper = status.CheckSlotPaper(0) ? 1 : 0;
}

void observe_disconnect() {
    std::lock_guard lock(snapshot_mutex);
    snapshot.state = CAPT_MONITOR_OFFLINE;
    snapshot.paper = -1;
}

void observe_document(bool active) {
    std::lock_guard lock(snapshot_mutex);
    snapshot.document_active = active;
    snapshot.confirmed = 0;
}

class ObservedPrinter : public Capt::BasicCaptPrinter<Deadline> {
public:
    using BasicCaptPrinter::BasicCaptPrinter;
    Capt::ExtendedStatus GetStatus() override {
        auto status = BasicCaptPrinter::GetStatus();
        observe_status(status);
        return status;
    }
};

int waiting_reason(const Capt::ExtendedStatus& state) {
    if ((state.Engine & Capt::JAM) != 0) return CAPT_WAIT_JAM;
    if ((state.Engine & Capt::DOOR_OPEN) != 0) return CAPT_WAIT_COVER;
    if ((state.Engine & Capt::NO_CARTRIDGE) != 0) return CAPT_WAIT_CARTRIDGE;
    if ((state.Engine & Capt::NO_PRINT_PAPER) != 0) return CAPT_WAIT_MEDIA;
    return CAPT_WAIT_READY;
}

template<class Operation>
int guarded(CaptMessage& result, Operation operation) noexcept {
    try {
        const std::string message = operation();
        std::snprintf(result.text, sizeof(result.text), "%s", message.c_str());
        return 0;
    } catch (const PrinterWait& e) {
        std::snprintf(result.text, sizeof(result.text), "%s", e.what());
        return e.code;
    } catch (const std::exception& e) {
        std::snprintf(result.text, sizeof(result.text), "%s", e.what());
    } catch (...) {
        std::snprintf(result.text, sizeof(result.text), "Unknown native error");
    }
    return 1;
}

Capt::PageParams page_params(size_t size, uint32_t width, uint32_t height) {
    // Match the A4 profile and upper raster limits from libcapt's printpbm example.
    if (!width || width > 4960 || width % 8 || !height || height > 7040 ||
        size != static_cast<size_t>(width / 8) * height) {
        throw std::runtime_error("Expected a complete A4 profile raster (byte-aligned width up to 4960, height up to 7040)");
    }
    return {
        .PaperSize = 0x09, .TonerDensity = 0x3f, .Mode = 0,
        .Resolution = Capt::RES_600, .SmoothEnable = true, .TonerSaving = false,
        .MarginLeft = 1, .MarginTop = 1,
        .ImageLineSize = static_cast<uint16_t>(width / 8),
        .ImageLines = static_cast<uint16_t>(height), .PaperWidth = 4960,
        .PaperHeight = 7014,
    };
}

std::wstring single_printer() {
    auto devices = find_lbp810();
    if (devices.empty()) throw PrinterWait(CAPT_WAIT_OFFLINE, "Canon LBP-810 USB interface (04A9:260A) not found");
    if (devices.size() != 1) throw std::runtime_error("More than one Canon LBP-810 interface found; connect only one");
    return std::move(devices.front());
}

template<class Operation>
std::string with_printer(Operation operation, DWORD timeout_ms = 5000) {
    UsbStreambuf usb(single_printer(), timeout_ms);
    std::iostream stream(&usb);
    stream.exceptions(std::ios::badbit | std::ios::failbit);
    try {
        auto result = operation(stream);
        usb.check_error();
        return result;
    } catch (const std::ios_base::failure&) {
        usb.check_error();
        throw;
    }
}
}

struct CaptPrintSession {
    UsbStreambuf usb{single_printer()};
    std::iostream stream{&usb};
    ObservedPrinter printer{stream};
    bool reserved = false;
    bool online = false;
    unsigned submitted = 0;
    unsigned confirmed = 0;
    size_t block_size = 0;

    CaptPrintSession() { stream.exceptions(std::ios::badbit | std::ios::failbit); }

    ~CaptPrintSession() {
        try { if (online && stream.good()) printer.GoOffline(); } catch (...) {}
        try { if (reserved && stream.good()) printer.ReleaseUnit(); } catch (...) {}
        observe_document(false);
    }

    static bool blocked(const Capt::ExtendedStatus& state) {
        return state.FatalError() || state.VideoDataError() || state.Rejected() || state.Misprint() ||
               (state.Engine & (Capt::JAM | Capt::DOOR_OPEN | Capt::NO_PRINT_PAPER | Capt::NO_CARTRIDGE)) != 0;
    }

    void start() {
        const auto initial = printer.GetStatus();
        const auto misprint_flags = Capt::MIS_PRINT | Capt::MIS_PRINT_2;
        const bool cleared_jam = (initial.Misprint() || initial.Rejected()) &&
            (initial.Engine & ~misprint_flags) == 0 &&
            (initial.Controller & ~Capt::PRINT_REJECTED) == 0 && !initial.FatalError() &&
            initial.CheckSlotPaper(0);
        if (initial.ServiceCall())
            throw std::runtime_error("Printer reports a service-call error");
        if ((!cleared_jam && (!initial.Ready() || blocked(initial))) ||
            initial.IsPrinting() || initial.UnitReserved()) {
            std::ostringstream error;
            error << "Waiting for Canon LBP-810. " << initial;
            throw PrinterWait(waiting_reason(initial), error.str());
        }
        reserved = true;
        printer.ReserveUnit();
        printer.ClearError();
        const auto ready = printer.WaitStatus(Deadline{Clock::now() + 15s},
            [](const Capt::ExtendedStatus& state) { return state.Ready() || blocked(state); }, 250ms);
        if (ready && ready->ServiceCall()) throw std::runtime_error("Printer reports a service-call error");
        if (!ready || !ready->Ready() || blocked(*ready))
            throw PrinterWait(ready ? waiting_reason(*ready) : CAPT_WAIT_READY,
                              "Printer is not ready after CAPT error reset");
        online = true;
        if (!printer.GoOnline(0)) throw std::runtime_error("Printer did not go online");
        block_size = printer.GetPrinterInfo().BlockSize;
        if (block_size == 0 || block_size > UINT16_MAX - 4)
            throw std::runtime_error("Invalid CAPT block size");
        observe_document(true);
    }

    void update_confirmed(const Capt::ExtendedStatus& state) {
        if (state.Printed <= submitted && state.Printed > confirmed) {
            confirmed = state.Printed;
            std::lock_guard lock(snapshot_mutex);
            snapshot.confirmed = confirmed;
        }
    }

    [[noreturn]] void state_error(const char* message, const Capt::ExtendedStatus& state) {
        std::ostringstream error;
        error << message << ". " << state;
        throw std::runtime_error(error.str());
    }

    void send(const uint8_t* raster, size_t size, uint32_t width, uint32_t height) {
        const auto params = page_params(size, width, height);
        const Deadline deadline{Clock::now() + 90s};
        const auto ready = printer.WaitStatus(deadline, [this](const Capt::ExtendedStatus& state) {
            update_confirmed(state);
            return blocked(state) || !state.Online() || (state.Ready() && state.Start == submitted);
        }, 100ms);
        if (!ready) throw std::runtime_error("Timed out waiting for the next CAPT page slot");
        if (blocked(*ready) || !ready->Online())
            state_error("Printer declined the next page", *ready);

        std::stringbuf input(std::string(reinterpret_cast<const char*>(raster), size), std::ios::in);
        Capt::Compression::ScoaStreambuf encoder(input, params.ImageLineSize, params.ImageLines);
        if (!printer.WriteVideoData(deadline, params, encoder, block_size)) {
            const auto state = printer.GetStatus();
            update_confirmed(state);
            state_error("Page outcome uncertain. Printer stopped accepting page data", state);
        }
        ++submitted;
    }

    void finish() {
        if (submitted) {
            const auto state = printer.WaitStatus(Deadline{Clock::now() + 90s},
                [this](const Capt::ExtendedStatus& status) {
                    update_confirmed(status);
                    return blocked(status) || (confirmed == submitted && !status.IsPrinting());
                }, 200ms);
            if (!state) throw std::runtime_error("Timed out waiting for confirmed printing of all submitted pages");
            if (blocked(*state) || !state->Ready())
                state_error("Printer did not report successful completion", *state);
        }
        printer.GoOffline();
        online = false;
        printer.ReleaseUnit();
        reserved = false;
    }
};

int capt_devices(CaptMessage* result) {
    return guarded(*result, [] {
        const auto count = find_lbp810().size();
        if (count == 0) return std::string("Canon LBP-810 USB interface (04A9:260A) not found");
        return "Canon LBP-810 USB interfaces (04A9:260A): " + std::to_string(count);
    });
}

int capt_status(CaptMessage* result) {
    return guarded(*result, [] {
        return with_printer([](std::iostream& stream) {
            const auto status = Capt::Protocol::PC_GET_EXTENDED_STATUS(stream);
            std::ostringstream text;
            text << (status.Ready() ? "Ready" : "Not ready")
                 << (status.IsPrinting() ? " (printing)" : "")
                 << "\n" << status;
            return text.str();
        });
    });
}

void capt_refresh_snapshot(void) {
    try {
        with_printer([](std::iostream& stream) {
            observe_status(Capt::Protocol::PC_GET_EXTENDED_STATUS(stream));
            return std::string{};
        }, 800);
    } catch (const Capt::ProtocolError&) {
        std::lock_guard lock(snapshot_mutex);
        snapshot.state = CAPT_MONITOR_ERROR;
        snapshot.paper = -1;
    } catch (...) {
        observe_disconnect();
    }
}

CaptSnapshot capt_read_snapshot(void) {
    std::lock_guard lock(snapshot_mutex);
    return snapshot;
}

int capt_check_raster(const uint8_t* raster, size_t size, uint32_t width,
                      uint32_t height, size_t* compressed, CaptMessage* result) {
    return guarded(*result, [&] {
        const auto params = page_params(size, width, height);
        const std::string original(reinterpret_cast<const char*>(raster), size);
        std::stringbuf input(original, std::ios::in);
        Capt::Compression::ScoaStreambuf encoder(input, params.ImageLineSize, params.ImageLines);
        const std::string encoded{std::istreambuf_iterator<char>(&encoder), {}};
        std::stringbuf packed(encoded, std::ios::in);
        Capt::Compression::DecoderStreambuf decoder(packed, params.ImageLineSize);
        const std::string decoded{std::istreambuf_iterator<char>(&decoder), {}};
        if (decoded != original) throw std::runtime_error("SCoA round-trip mismatch");
        *compressed = encoded.size();
        return std::string{};
    });
}

int capt_print(const uint8_t* raster, size_t size, uint32_t width,
               uint32_t height, CaptMessage* result) {
    CaptPrintSession* session = nullptr;
    int code = capt_begin_document(&session, result);
    if (code) return code;
    std::unique_ptr<CaptPrintSession> handle(session);
    uint32_t confirmed = 0;
    code = capt_send_page(session, raster, size, width, height, &confirmed, result);
    if (code) return code;
    return capt_finish_document(session, &confirmed, result);
}

int capt_begin_document(CaptPrintSession** session, CaptMessage* result) {
    return guarded(*result, [&] {
        try {
            auto handle = std::make_unique<CaptPrintSession>();
            try { handle->start(); }
            catch (const std::ios_base::failure&) { handle->usb.check_error(); throw; }
            *session = handle.release();
        } catch (const std::system_error& error) {
            throw PrinterWait(CAPT_WAIT_OFFLINE, error.what());
        }
        return std::string{};
    });
}

int capt_send_page(CaptPrintSession* session, const uint8_t* raster, size_t size,
                   uint32_t width, uint32_t height, uint32_t* confirmed, CaptMessage* result) {
    int code = guarded(*result, [&] {
        try { session->send(raster, size, width, height); }
        catch (const std::ios_base::failure&) { session->usb.check_error(); throw; }
        return std::string{};
    });
    *confirmed = session->confirmed;
    return code;
}

int capt_finish_document(CaptPrintSession* session, uint32_t* confirmed, CaptMessage* result) {
    int code = guarded(*result, [&] {
        try { session->finish(); }
        catch (const std::ios_base::failure&) { session->usb.check_error(); throw; }
        return std::string("Printer confirmed ") + std::to_string(session->confirmed) + " page(s).";
    });
    *confirmed = session->confirmed;
    return code;
}

void capt_close_document(CaptPrintSession* session) { delete session; }
