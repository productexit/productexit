import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The listing's video and photos. The video opens on its provider's site in Safari; a photo opens full screen, where it
/// can be zoomed.
struct Gallery: View {
    let gallery: ListingSections.Gallery
    let name: String
    @Environment(\.openURL) private var openURL
    @State private var opened: Opened?

    private struct Opened: Identifiable {
        let index: Int
        var id: Int { index }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if let video = gallery.video {
                Button { openURL(video.url) } label: {
                    Label(video.title, systemImage: "play.rectangle.fill")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.brand(.ink))
                .accessibilityHint("Opens in Safari")
            }
            if !gallery.images.isEmpty {
                ScrollView(.horizontal) {
                    LazyHStack(spacing: 12) {
                        ForEach(Array(gallery.images.enumerated()), id: \.element.id) { index, image in
                            Button { opened = Opened(index: index) } label: {
                                Photo(path: image.url, fit: false)
                                    .frame(width: 260, height: 170)
                                    .clipShape(.rect(cornerRadius: 14))
                                    .overlay { RoundedRectangle(cornerRadius: 14).strokeBorder(Color.peBorder) }
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel("Photo \(index + 1) of \(gallery.images.count)")
                            .accessibilityHint("Opens it full screen")
                        }
                    }
                }
                .scrollIndicators(.hidden)
            }
        }
        .fullScreenCover(item: $opened) { opened in
            PhotoViewer(images: gallery.images, name: name, start: opened.index)
        }
    }
}

/// One photo, loading.
private struct Photo: View {
    let path: String
    /// The whole photo, or filling its frame.
    let fit: Bool
    @Environment(\.apiBaseURL) private var baseURL

    var body: some View {
        AsyncImage(url: ImageAddress.url(path, base: baseURL)) { phase in
            switch phase {
            case .success(let image):
                image.resizable().aspectRatio(contentMode: fit ? .fit : .fill)
            case .failure:
                Image(systemName: "photo").font(.largeTitle).foregroundStyle(Color.peTextMuted)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Color.peInset)
                    .accessibilityLabel("Couldn't load this photo")
            case .empty:
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.peInset)
            @unknown default:
                Color.peInset
            }
        }
    }
}

/// Every photo full screen: swipe between them, pinch or double-tap to zoom.
private struct PhotoViewer: View {
    let images: [ListingDetail.Image]
    let name: String
    @State private var index: Int
    @Environment(\.dismiss) private var dismiss

    init(images: [ListingDetail.Image], name: String, start: Int) {
        self.images = images
        self.name = name
        _index = State(initialValue: start)
    }

    var body: some View {
        NavigationStack {
            TabView(selection: $index) {
                ForEach(Array(images.enumerated()), id: \.element.id) { offset, image in
                    ZoomablePhoto(path: image.url)
                        .tag(offset)
                        .accessibilityLabel("Photo \(offset + 1) of \(images.count) of \(name)")
                }
            }
            .tabViewStyle(.page(indexDisplayMode: images.count > 1 ? .always : .never))
            .background(Color.black.ignoresSafeArea())
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Done") { dismiss() } }
            }
            .toolbarBackground(.visible, for: .navigationBar)
            .toolbarColorScheme(.dark, for: .navigationBar)
            .navigationTitle("\(index + 1) of \(images.count)")
            .navigationBarTitleDisplayMode(.inline)
        }
    }
}

private struct ZoomablePhoto: View {
    let path: String
    @State private var scale = 1.0
    @State private var settled = 1.0
    @State private var offset = CGSize.zero
    @State private var settledOffset = CGSize.zero

    var body: some View {
        Photo(path: path, fit: true)
            .scaleEffect(scale)
            .offset(offset)
            .gesture(
                MagnifyGesture()
                    .onChanged { scale = min(5, max(1, settled * $0.magnification)) }
                    .onEnded { _ in
                        settled = scale
                        if scale == 1 { reset() }
                    }
            )
            .simultaneousGesture(
                // Only once zoomed in, so a swipe at 1× still moves to the next photo.
                DragGesture()
                    .onChanged { value in
                        guard settled > 1 else { return }
                        offset = CGSize(width: settledOffset.width + value.translation.width, height: settledOffset.height + value.translation.height)
                    }
                    .onEnded { _ in settledOffset = offset },
                including: settled > 1 ? .all : .subviews
            )
            .onTapGesture(count: 2) {
                withAnimation(.snappy) {
                    if settled > 1 { reset() } else { (scale, settled) = (2.5, 2.5) }
                }
            }
            .accessibilityAddTraits(.isImage)
            .accessibilityAction(named: settled > 1 ? "Zoom out" : "Zoom in") {
                if settled > 1 { reset() } else { (scale, settled) = (2.5, 2.5) }
            }
    }

    private func reset() {
        (scale, settled, offset, settledOffset) = (1, 1, .zero, .zero)
    }
}
