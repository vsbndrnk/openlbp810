#include "libcapt/Protocol/Protocol.hpp"
#include "libcapt/Protocol/ExtendedStatus.hpp"

#include <array>
#include <iostream>
#include <sstream>
#include <stdexcept>
#include <string>

class ScriptedTransport final : public std::streambuf {
public:
    explicit ScriptedTransport(std::string reply) : reply_(std::move(reply), std::ios::in) {}
    std::string sent() const { return request_.str(); }

protected:
    int_type underflow() override { return reply_.sgetc(); }
    int_type uflow() override { return reply_.sbumpc(); }
    std::streamsize xsputn(const char* data, std::streamsize size) override {
        return request_.sputn(data, size);
    }

private:
    std::stringbuf reply_;
    std::stringbuf request_{std::ios::out};
};

int main() {
    // A0A0 extended status, 20 bytes including the CAPT header.
    const std::array<unsigned char, 20> packet{
        0xa0, 0xa0, 20, 0, 0x50, 0, 0, 0, 0x80, 0,
        0, 0, 7, 0, 7, 0, 7, 0, 7, 0,
    };
    const std::string reply(reinterpret_cast<const char*>(packet.data()), packet.size());
    ScriptedTransport transport(reply);
    std::iostream wire(&transport);
    wire.exceptions(std::ios::failbit | std::ios::badbit);
    const auto status = Capt::Protocol::PC_GET_EXTENDED_STATUS(wire);
    if (!status.Ready() || status.UnitReserved() || !status.CheckSlotPaper(0) ||
        status.Printed != 7 || transport.sent() != std::string("\xa0\xa0\x04\x00", 4)) {
        std::cerr << "Unexpected CAPT request or decoded status\n";
        return 1;
    }

    ScriptedTransport truncated(reply.substr(0, 5));
    std::iostream broken(&truncated);
    broken.exceptions(std::ios::failbit | std::ios::badbit);
    try {
        Capt::Protocol::PC_GET_EXTENDED_STATUS(broken);
    } catch (const std::ios_base::failure&) {
        return 0;
    }
    std::cerr << "Truncated CAPT response was accepted\n";
    return 1;
}
