import SwiftUI

@main
struct MineuteApp: App {
    var body: some Scene {
        WindowGroup { ConnectView() }
    }
}

private struct Preset: Codable, Identifiable {
    let name: String
    let address: String
    var id: String { address }
}

struct ConnectView: View {
    @AppStorage("mineute.presets") private var saved = Data()
    @State private var address = ""
    @State private var name = ""
    @State private var pending: MineuteHost?
    @State private var session: MineuteHost?
    @FocusState private var editing: Bool

    private var host: MineuteHost? { MineuteHost(address) }
    private var presets: [Preset] {
        (try? JSONDecoder().decode([Preset].self, from: saved)) ?? []
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Label("Play from your PC", systemImage: "gamecontroller.fill")
                        .font(.title2.bold())
                        .foregroundStyle(Color.accentColor)
                    Text("Start a Mineute on Windows or Linux, then enter the address shown by the host.")
                        .foregroundStyle(.secondary)
                }
                Section {
                    TextField("192.168.1.20:9019", text: $address)
                        .accessibilityLabel("Host address")
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .keyboardType(.URL)
                        .focused($editing)
                        .submitLabel(.go)
                        .onSubmit { pending = host }
                    if !address.isEmpty && host == nil {
                        Text("Use a private IPv4 address or an HTTPS URL with the host port. Leave out passwords and paths.")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                    Button {
                        editing = false
                        pending = host
                    } label: {
                        Label("Connect to a Mineute", systemImage: "play.fill")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)
                    .disabled(host == nil)
                } header: {
                    Text("Host address")
                } footer: {
                    Text("For Global, enter the full address, such as https://home.example:9019.")
                }

                Section {
                    HStack {
                        TextField("Name (optional)", text: $name)
                        Button("Save preset") {
                            guard let host else { return }
                            let label = name.trimmingCharacters(in: .whitespacesAndNewlines)
                            let preset = Preset(name: String(label.prefix(64)), address: host.id)
                            store([preset] + presets.filter { $0.id != host.id })
                            name = ""
                        }
                        .buttonStyle(.borderless)
                        .disabled(host == nil)
                    }
                    ForEach(presets) { preset in
                        Button {
                            address = preset.address
                            name = preset.name
                            editing = false
                        } label: {
                            HStack {
                                VStack(alignment: .leading) {
                                    if !preset.name.isEmpty { Text(preset.name).bold() }
                                    Text(preset.address).font(.subheadline).foregroundStyle(.secondary)
                                }
                                Spacer()
                                Image(systemName: "arrow.up.left")
                            }
                        }
                    }
                    .onDelete { indices in
                        var next = presets
                        next.remove(atOffsets: indices)
                        store(next)
                    }
                } header: {
                    Text("Saved hosts")
                } footer: {
                    Text("Tap a host to fill the address. Swipe to remove it. Presets stay on this device.")
                }
            }
            .navigationTitle("Mineute")
            .scrollDismissesKeyboard(.interactively)
            .toolbar {
                ToolbarItem(placement: .navigationBarTrailing) {
                    Text("v" + (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? ""))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            .alert(item: $pending) { target in
                let text = target.isGlobal
                    ? "The host can see and log your IP address. Continue only if this is your trusted Mineute. Enter your password in the player."
                    : "Local play uses unencrypted HTTP. Anyone on this subnet may connect. Use only a trusted private network."
                return Alert(
                    title: Text(target.isGlobal ? "Trust this host?" : "Connect over LAN?"),
                    message: Text(target.id + "\n\n" + text),
                    primaryButton: .default(Text(target.isGlobal ? "I trust this host" : "Continue")) {
                        session = target
                    },
                    secondaryButton: .cancel()
                )
            }
            .fullScreenCover(item: $session) { target in
                PlayView(host: target) { session = nil }
            }
        }
    }

    private func store(_ values: [Preset]) {
        if let data = try? JSONEncoder().encode(values) { saved = data }
    }
}

private struct PlayView: View {
    let host: MineuteHost
    let close: () -> Void
    @Environment(\.scenePhase) private var phase
    @State private var error: String?
    @State private var loading = true
    @State private var attempt = UUID()

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Button(action: close) {
                    Label("Close", systemImage: "xmark")
                }
                Spacer()
                if loading { ProgressView() }
                Label(host.url.host ?? "", systemImage: host.isGlobal ? "lock.fill" : "wifi")
                    .font(.footnote)
                    .lineLimit(1)
            }
            .padding(.horizontal)
            .frame(height: 44)
            if let error {
                Spacer()
                Text(error).multilineTextAlignment(.center).padding()
                Button("Try again") {
                    self.error = nil
                    loading = true
                    attempt = UUID()
                }.buttonStyle(.borderedProminent)
                Spacer()
            } else {
                PlayerWebView(host: host, loading: $loading, failure: $error)
                    .id(attempt)
            }
        }
        .interactiveDismissDisabled()
        .onChange(of: phase) { state in
            if state == .background { close() }
        }
    }
}
