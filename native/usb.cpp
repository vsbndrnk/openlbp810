#include "usb.hpp"
#include <setupapi.h>

#include <algorithm>
#include <cwctype>
#include <stdexcept>
#include <system_error>
#include <string_view>

namespace {
constexpr GUID printer_interface{
    0x28d78fad, 0x5a12, 0x11d1, {0xae, 0x5b, 0x00, 0x00, 0xf8, 0x03, 0xa8, 0xc2}
};

[[noreturn]] void fail(const char* action, DWORD code = GetLastError()) {
    throw std::system_error(static_cast<int>(code), std::system_category(), action);
}

struct DeviceList {
    HDEVINFO value = SetupDiGetClassDevsW(&printer_interface, nullptr, nullptr,
                                         DIGCF_PRESENT | DIGCF_DEVICEINTERFACE);
    ~DeviceList() {
        if (value != INVALID_HANDLE_VALUE) SetupDiDestroyDeviceInfoList(value);
    }
};

struct Event {
    HANDLE value = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    ~Event() {
        if (value) CloseHandle(value);
    }
};
}

std::vector<std::wstring> find_lbp810() {
    DeviceList list;
    if (list.value == INVALID_HANDLE_VALUE) fail("SetupDiGetClassDevsW");

    std::vector<std::wstring> found;
    for (DWORD i = 0;; ++i) {
        SP_DEVICE_INTERFACE_DATA iface{};
        iface.cbSize = sizeof(iface);
        if (!SetupDiEnumDeviceInterfaces(list.value, nullptr, &printer_interface, i, &iface)) {
            const DWORD error = GetLastError();
            if (error == ERROR_NO_MORE_ITEMS) break;
            fail("SetupDiEnumDeviceInterfaces", error);
        }
        DWORD size = 0;
        SetupDiGetDeviceInterfaceDetailW(list.value, &iface, nullptr, 0, &size, nullptr);
        if (GetLastError() != ERROR_INSUFFICIENT_BUFFER || size < sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_W)) {
            fail("SetupDiGetDeviceInterfaceDetailW sizing");
        }
        std::vector<char> buffer(size);
        auto* detail = reinterpret_cast<SP_DEVICE_INTERFACE_DETAIL_DATA_W*>(buffer.data());
        detail->cbSize = sizeof(*detail);
        if (!SetupDiGetDeviceInterfaceDetailW(list.value, &iface, detail, size, nullptr, nullptr)) {
            fail("SetupDiGetDeviceInterfaceDetailW");
        }
        std::wstring path(detail->DevicePath);
        auto lower = path;
        std::transform(lower.begin(), lower.end(), lower.begin(), [](wchar_t c) {
            return static_cast<wchar_t>(std::towlower(c));
        });
        constexpr std::wstring_view prefix = LR"(\\?\usb#vid_04a9&pid_260a)";
        if (lower.starts_with(prefix) && lower.size() > prefix.size() &&
            (lower[prefix.size()] == L'#' || lower[prefix.size()] == L'&')) {
            found.push_back(std::move(path));
        }
    }
    return found;
}

UsbStreambuf::UsbStreambuf(const std::wstring& path, DWORD timeout_ms)
    : device_(CreateFileW(path.c_str(), GENERIC_READ | GENERIC_WRITE, 0,
                          nullptr, OPEN_EXISTING, FILE_FLAG_OVERLAPPED, nullptr)), timeout_ms_(timeout_ms) {
    if (device_ == INVALID_HANDLE_VALUE) fail("CreateFileW for LBP-810");
}

UsbStreambuf::~UsbStreambuf() { CloseHandle(device_); }

DWORD UsbStreambuf::transfer(bool writing, void* data, DWORD size) {
    Event event;
    if (!event.value) fail("CreateEventW");
    OVERLAPPED operation{};
    operation.hEvent = event.value;
    DWORD transferred = 0;
    const BOOL done = writing
        ? WriteFile(device_, data, size, &transferred, &operation)
        : ReadFile(device_, data, size, &transferred, &operation);
    if (!done) {
        const DWORD error = GetLastError();
        if (error != ERROR_IO_PENDING) fail(writing ? "USB write" : "USB read", error);
        const DWORD wait = WaitForSingleObject(event.value, timeout_ms_);
        if (wait != WAIT_OBJECT_0) {
            const DWORD wait_error = wait == WAIT_TIMEOUT ? ERROR_TIMEOUT : GetLastError();
            CancelIoEx(device_, &operation);
            GetOverlappedResult(device_, &operation, &transferred, TRUE);
            fail(writing ? "USB write wait" : "USB read wait", wait_error);
        }
        if (!GetOverlappedResult(device_, &operation, &transferred, FALSE)) {
            fail(writing ? "USB write completion" : "USB read completion");
        }
    }
    if (transferred == 0) fail(writing ? "Empty USB write" : "Empty USB read", ERROR_NO_DATA);
    return transferred;
}

void UsbStreambuf::check_error() const {
    if (read_error_) std::rethrow_exception(read_error_);
}

UsbStreambuf::int_type UsbStreambuf::underflow() {
    if (gptr() != egptr()) return traits_type::to_int_type(*gptr());
    if (read_error_) return traits_type::eof();
    try {
        const DWORD amount = transfer(false, input_, sizeof(input_));
        setg(input_, input_, input_ + amount);
        return traits_type::to_int_type(*gptr());
    } catch (...) {
        // libcapt can discard unread bytes in a destructor. Never throw from underflow.
        read_error_ = std::current_exception();
        return traits_type::eof();
    }
}

UsbStreambuf::int_type UsbStreambuf::overflow(int_type value) {
    if (traits_type::eq_int_type(value, traits_type::eof())) return traits_type::not_eof(value);
    const char byte = traits_type::to_char_type(value);
    xsputn(&byte, 1);
    return value;
}

std::streamsize UsbStreambuf::xsputn(const char* data, std::streamsize size) {
    if (size == 0) return 0;
    if (size < 0 || static_cast<size_t>(size) > 65535 - output_.size())
        throw std::runtime_error("CAPT packet exceeds USB output buffer");
    output_.insert(output_.end(), data, data + size);
    return size;
}

int UsbStreambuf::sync() {
    size_t done = 0;
    while (done < output_.size()) {
        done += transfer(true, output_.data() + done, static_cast<DWORD>(output_.size() - done));
    }
    output_.clear();
    return 0;
}
