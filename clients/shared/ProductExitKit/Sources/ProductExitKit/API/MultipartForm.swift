import Foundation

/// A file to send.
public struct UploadFile: Sendable {
    let name: String
    let contentType: String
    let data: Data

    public init(name: String, contentType: String, data: Data) {
        self.name = name
        self.contentType = contentType
        self.data = data
    }
}

/// `multipart/form-data`, as a browser sends it.
struct MultipartForm {
    let contentType: String
    let body: Data

    init(fields: [String: String] = [:], field: String, files: [UploadFile]) {
        let boundary = "pe-\(UUID().uuidString)"
        var body = Data()
        func add(_ text: String) { body.append(Data(text.utf8)) }
        for (name, value) in fields.sorted(by: { $0.key < $1.key }) {
            add("--\(boundary)\r\nContent-Disposition: form-data; name=\"\(Self.quoted(name))\"\r\n\r\n\(value)\r\n")
        }
        for file in files {
            add("--\(boundary)\r\nContent-Disposition: form-data; name=\"\(Self.quoted(field))\"; filename=\"\(Self.quoted(file.name))\"\r\n")
            add("Content-Type: \(Self.quoted(file.contentType))\r\n\r\n")
            body.append(file.data)
            add("\r\n")
        }
        add("--\(boundary)--\r\n")
        self.body = body
        contentType = "multipart/form-data; boundary=\(boundary)"
    }

    /// Header values can't hold quotes or line breaks.
    private static func quoted(_ text: String) -> String {
        String(String.UnicodeScalarView(text.unicodeScalars.filter { $0 != "\"" && $0 != "\\" && $0.properties.generalCategory != .control }))
    }
}
