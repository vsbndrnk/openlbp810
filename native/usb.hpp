#pragma once
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <streambuf>
#include <exception>
#include <string>
#include <vector>

std::vector<std::wstring> find_lbp810();

class UsbStreambuf final : public std::streambuf {
public:
    explicit UsbStreambuf(const std::wstring& path, DWORD timeout_ms = 5000);
    ~UsbStreambuf() override;
    UsbStreambuf(const UsbStreambuf&) = delete;
    UsbStreambuf& operator=(const UsbStreambuf&) = delete;

    void check_error() const;

protected:
    int_type underflow() override;
    int_type overflow(int_type value) override;
    std::streamsize xsputn(const char* data, std::streamsize size) override;

    int sync() override;

private:
    DWORD transfer(bool writing, void* data, DWORD size);
    HANDLE device_;
    DWORD timeout_ms_;
    std::exception_ptr read_error_;
    std::vector<char> output_;
    char input_[4096]{};
};
